import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, isApiError } from '#/lib/api/api-error';
import { type SessionEnvelope, sessionEnvelopeSchema } from '#/lib/api/schemas';
import { setAuthFailureHandler } from '#/lib/auth/auth-failure';

const authMocks = vi.hoisted(() => ({
  client: {
    auth: {
      getSession: vi.fn(),
      refreshSession: vi.fn(),
      signOut: vi.fn(),
    },
  },
}));

vi.mock('#/lib/auth/client', () => ({
  getSupabaseBrowserClient: () => authMocks.client,
}));

vi.stubEnv('VITE_API_URL', 'https://api.example.invalid');
vi.stubEnv('VITE_SUPABASE_URL', 'https://example.supabase.invalid');
vi.stubEnv('VITE_SUPABASE_ANON_KEY', 'anon-key');

const { apiFetch } = await import('#/lib/api/api-fetch');

const VALID_ENVELOPE: SessionEnvelope = {
  user: { id: 1, email: 'ada@example.com', name: 'Ada', avatarUrl: '' },
  workspace: { id: 2, slug: 'ada', name: 'Ada', role: 'admin' },
  projects: [
    {
      id: 3,
      slug: 'first',
      name: 'My first project',
      role: 'admin',
      displayPrefix: 'MYF',
    },
  ],
};

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function textResponse(body: string, status: number): Response {
  return new Response(body, { status });
}

let fetchMock: ReturnType<typeof vi.fn>;
let failureHandler: (returnTo: string) => void;

beforeEach(() => {
  authMocks.client.auth.getSession.mockReset().mockResolvedValue({
    data: { session: { access_token: 'token-1' } },
    error: null,
  });
  authMocks.client.auth.refreshSession.mockReset().mockResolvedValue({
    data: { session: { access_token: 'token-2' } },
    error: null,
  });
  authMocks.client.auth.signOut.mockReset().mockResolvedValue({ error: null });

  fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);

  failureHandler = vi.fn();
  setAuthFailureHandler(failureHandler);
});

afterEach(() => {
  setAuthFailureHandler(undefined);
  vi.unstubAllGlobals();
});

describe('apiFetch', () => {
  it('attaches the bearer token and omits workspace by default', async () => {
    fetchMock.mockResolvedValue(jsonResponse(VALID_ENVELOPE));

    const result = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    });

    expect(result).toEqual(VALID_ENVELOPE);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    const headers = init.headers as Record<string, string>;

    expect(url).toBe('https://api.example.invalid/api/v1/me');
    expect(headers.Authorization).toBe('Bearer token-1');
    expect(headers['X-Workspace-ID']).toBeUndefined();
    expect(headers['Content-Type']).toBeUndefined();
    expect(init.credentials).toBe('omit');
  });

  it('sends X-Workspace-ID only when workspaceId is passed', async () => {
    fetchMock.mockResolvedValue(jsonResponse(VALID_ENVELOPE));

    await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
      workspaceId: 42,
    });

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    const headers = init.headers as Record<string, string>;

    expect(headers['X-Workspace-ID']).toBe('42');
  });

  it('sends JSON content type only when there is a body', async () => {
    fetchMock
      .mockResolvedValueOnce(jsonResponse(VALID_ENVELOPE))
      .mockResolvedValueOnce(jsonResponse(VALID_ENVELOPE));

    await apiFetch('/api/v1/session', {
      method: 'POST',
      body: { hello: 'world' },
      schema: sessionEnvelopeSchema,
    });

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    const headers = init.headers as Record<string, string>;

    expect(headers['Content-Type']).toBe('application/json');
    expect(init.body).toBe(JSON.stringify({ hello: 'world' }));
  });

  it('fails with unauthorized when there is no session', async () => {
    authMocks.client.auth.getSession.mockResolvedValue({
      data: { session: null },
      error: null,
    });

    const error = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    }).catch((caught) => caught);

    expect(isApiError(error)).toBe(true);
    expect(error).toMatchObject({ status: 401, code: 'unauthorized' });
    expect(fetchMock).not.toHaveBeenCalled();
    expect(failureHandler).toHaveBeenCalledTimes(1);
  });

  it('refreshes once on 401 and retries with the new token', async () => {
    fetchMock
      .mockResolvedValueOnce(textResponse('Unauthorized', 401))
      .mockResolvedValueOnce(jsonResponse(VALID_ENVELOPE));

    const result = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    });

    expect(result).toEqual(VALID_ENVELOPE);
    expect(authMocks.client.auth.refreshSession).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);

    const firstInit = fetchMock.mock.calls[0][1] as RequestInit;
    const secondInit = fetchMock.mock.calls[1][1] as RequestInit;

    expect((firstInit.headers as Record<string, string>).Authorization).toBe(
      'Bearer token-1',
    );
    expect((secondInit.headers as Record<string, string>).Authorization).toBe(
      'Bearer token-2',
    );
    expect(failureHandler).not.toHaveBeenCalled();
  });

  it('fails once after a second 401 without looping', async () => {
    fetchMock.mockResolvedValue(textResponse('Unauthorized', 401));

    const error = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    }).catch((caught) => caught);

    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 401, code: 'unauthorized' });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(authMocks.client.auth.refreshSession).toHaveBeenCalledTimes(1);
    expect(authMocks.client.auth.signOut).toHaveBeenCalledWith({
      scope: 'local',
    });
    expect(failureHandler).toHaveBeenCalledTimes(1);
  });

  it('signs out locally and fails when refresh fails', async () => {
    fetchMock.mockResolvedValue(textResponse('Unauthorized', 401));
    authMocks.client.auth.refreshSession.mockResolvedValue({
      data: { session: null },
      error: { message: 'refresh token revoked' },
    });

    const error = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    }).catch((caught) => caught);

    expect(error).toMatchObject({ status: 401, code: 'unauthorized' });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(authMocks.client.auth.signOut).toHaveBeenCalledWith({
      scope: 'local',
    });
    expect(failureHandler).toHaveBeenCalledTimes(1);
  });

  it('shares one refresh across concurrent 401s', async () => {
    let resolveRefresh: (value: unknown) => void = () => {};
    const refreshDeferred = new Promise((resolve) => {
      resolveRefresh = resolve;
    });
    authMocks.client.auth.refreshSession.mockReturnValue(refreshDeferred);

    fetchMock.mockImplementation(async (_url: string, init: RequestInit) => {
      const headers = init.headers as Record<string, string>;
      if (headers.Authorization === 'Bearer token-2') {
        return jsonResponse(VALID_ENVELOPE);
      }
      return textResponse('Unauthorized', 401);
    });

    const first = apiFetch('/api/v1/me', { schema: sessionEnvelopeSchema });
    const second = apiFetch('/api/v1/me', { schema: sessionEnvelopeSchema });

    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    await vi.waitFor(() =>
      expect(authMocks.client.auth.refreshSession).toHaveBeenCalledTimes(1),
    );
    await new Promise((resolve) => setTimeout(resolve, 0));

    resolveRefresh({
      data: { session: { access_token: 'token-2' } },
      error: null,
    });

    const results = await Promise.all([first, second]);

    expect(results).toEqual([VALID_ENVELOPE, VALID_ENVELOPE]);
    expect(authMocks.client.auth.refreshSession).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(4);
  });

  it('maps JSON error bodies to typed codes', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({ error: 'not_provisioned' }, 404),
    );

    const error = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    }).catch((caught) => caught);

    expect(isApiError(error)).toBe(true);
    expect(error).toMatchObject({
      status: 404,
      code: 'not_provisioned',
      body: { error: 'not_provisioned' },
    });
  });

  it('maps plain-text failures to http_error', async () => {
    fetchMock.mockResolvedValue(textResponse('Internal Server Error', 500));

    const error = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    }).catch((caught) => caught);

    expect(error).toMatchObject({
      status: 500,
      code: 'http_error',
      body: 'Internal Server Error',
    });
  });

  it('rejects schema drift with validation_error', async () => {
    const drifted = {
      user: { id: 'not-a-number' },
      workspace: {},
      projects: [],
    };
    fetchMock.mockResolvedValue(jsonResponse(drifted));

    const error = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    }).catch((caught) => caught);

    expect(error).toMatchObject({
      status: 200,
      code: 'validation_error',
      body: drifted,
    });
  });

  it('maps rejected fetches to network_error', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'));

    const error = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    }).catch((caught) => caught);

    expect(error).toMatchObject({
      status: 0,
      code: 'network_error',
    });
  });

  it('rethrows AbortError rejections instead of mapping to network_error', async () => {
    const abortError = Object.assign(new Error('The operation was aborted.'), {
      name: 'AbortError',
    });
    fetchMock.mockRejectedValue(abortError);

    const result = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
    }).catch((caught) => caught);

    expect(result).toBe(abortError);
    expect(isApiError(result)).toBe(false);
  });

  it('rethrows rejections when the request signal is aborted', async () => {
    const controller = new AbortController();
    controller.abort();
    const abortError = new Error('request aborted');
    fetchMock.mockRejectedValue(abortError);

    const result = await apiFetch('/api/v1/me', {
      schema: sessionEnvelopeSchema,
      signal: controller.signal,
    }).catch((caught) => caught);

    expect(result).toBe(abortError);
    expect(isApiError(result)).toBe(false);
  });
});
