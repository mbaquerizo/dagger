import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '#/lib/api/api-error';
import { type SessionEnvelope, sessionEnvelopeSchema } from '#/lib/api/schemas';

const apiFetchMock = vi.hoisted(() => vi.fn());

vi.mock('#/lib/api/api-fetch', () => ({
  apiFetch: apiFetchMock,
}));

const { bootstrapSession, sessionQueryKey, sessionQueryOptions } = await import(
  '#/lib/api/session'
);

const ENVELOPE: SessionEnvelope = {
  user: { id: 1, email: 'ada@example.com', name: '', avatarUrl: '' },
  workspace: { id: 2, slug: 'ada', name: 'Ada', role: 'admin' },
  projects: [],
};

beforeEach(() => {
  apiFetchMock.mockReset();
});

describe('bootstrapSession', () => {
  it('loads GET /me when the user is already provisioned', async () => {
    apiFetchMock.mockResolvedValue(ENVELOPE);

    const result = await bootstrapSession();

    expect(result).toEqual(ENVELOPE);
    expect(apiFetchMock).toHaveBeenCalledTimes(1);
    expect(apiFetchMock).toHaveBeenCalledWith('/api/v1/me', {
      method: 'GET',
      schema: sessionEnvelopeSchema,
    });
  });

  it('posts to /session once on 404 not_provisioned', async () => {
    apiFetchMock
      .mockRejectedValueOnce(
        new ApiError({
          status: 404,
          code: 'not_provisioned',
          message: 'not_provisioned',
        }),
      )
      .mockResolvedValueOnce(ENVELOPE);

    const result = await bootstrapSession();

    expect(result).toEqual(ENVELOPE);
    expect(apiFetchMock).toHaveBeenCalledTimes(2);
    expect(apiFetchMock.mock.calls[0][0]).toBe('/api/v1/me');
    expect(apiFetchMock.mock.calls[1][0]).toBe('/api/v1/session');
    expect(apiFetchMock.mock.calls[1][1]).toMatchObject({ method: 'POST' });
  });

  it('rethrows other errors without provisioning', async () => {
    const failure = new ApiError({
      status: 500,
      code: 'http_error',
      message: 'API request failed with status 500',
    });
    apiFetchMock.mockRejectedValue(failure);

    await expect(bootstrapSession()).rejects.toBe(failure);
    expect(apiFetchMock).toHaveBeenCalledTimes(1);
  });
});

describe('sessionQueryOptions', () => {
  it('caches under the session key for 60 seconds', () => {
    expect(sessionQueryOptions.queryKey).toEqual(sessionQueryKey);
    expect(sessionQueryOptions.staleTime).toBe(60_000);
  });

  it('retries once only for non-ApiErrors or 5xx responses', () => {
    const retry = sessionQueryOptions.retry as (
      failureCount: number,
      error: unknown,
    ) => boolean;

    expect(retry(0, new Error('network down'))).toBe(true);
    expect(retry(1, new Error('network down'))).toBe(false);
    expect(
      retry(
        0,
        new ApiError({
          status: 502,
          code: 'http_error',
          message: 'bad gateway',
        }),
      ),
    ).toBe(true);
    expect(
      retry(
        0,
        new ApiError({ status: 404, code: 'not_provisioned', message: 'none' }),
      ),
    ).toBe(false);
  });
});
