import type { SupabaseClient } from '@supabase/supabase-js';
import type { ZodType } from 'zod';
import { onAuthFailure } from '#/lib/auth/auth-failure';
import { getSupabaseBrowserClient } from '#/lib/auth/client';
import { config } from '#/lib/config';
import { ApiError, type ApiErrorCode } from './api-error';

/** The single place the Go API base URL is declared. */
const API_BASE_URL = config.apiUrl.replace(/\/+$/, '');

export interface ApiFetchOptions<T> {
  method?: 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE';
  body?: unknown;
  schema: ZodType<T>;
  signal?: AbortSignal;
  workspaceId?: number | string;
}

type AuthClient = Pick<SupabaseClient, 'auth'>;

interface RefreshResult {
  accessToken: string | null;
  error: unknown;
}

const KNOWN_ERROR_CODES: ReadonlySet<ApiErrorCode> = new Set([
  'unauthorized',
  'not_provisioned',
  'workspace_not_found',
  'invalid_workspace',
  'project_not_found',
  'validation_error',
]);

let refreshPromise: Promise<RefreshResult> | null = null;

function refreshSessionOnce(client: AuthClient): Promise<RefreshResult> {
  if (!refreshPromise) {
    refreshPromise = (async (): Promise<RefreshResult> => {
      try {
        const { data, error } = await client.auth.refreshSession();

        if (error) {
          return { accessToken: null, error };
        }

        const token =
          data?.session?.access_token ?? (await readSessionToken(client));

        if (!token) {
          return {
            accessToken: null,
            error: new Error('Refresh did not return a session'),
          };
        }

        return { accessToken: token, error: null };
      } catch (error) {
        return { accessToken: null, error };
      } finally {
        refreshPromise = null;
      }
    })();
  }

  return refreshPromise;
}

async function readSessionToken(client: AuthClient): Promise<string | null> {
  try {
    const { data, error } = await client.auth.getSession();

    if (error || !data.session?.access_token) {
      return null;
    }

    return data.session.access_token;
  } catch {
    return null;
  }
}

function requestUrl(path: string): string {
  return `${API_BASE_URL}${path.startsWith('/') ? path : `/${path}`}`;
}

function isAbortError(error: unknown): boolean {
  return (
    typeof error === 'object' &&
    error !== null &&
    'name' in error &&
    error.name === 'AbortError'
  );
}

async function sendRequest<T>(
  url: string,
  accessToken: string,
  options: ApiFetchOptions<T>,
): Promise<Response> {
  const headers: Record<string, string> = {
    Authorization: `Bearer ${accessToken}`,
  };

  if (options.workspaceId !== undefined) {
    headers['X-Workspace-ID'] = String(options.workspaceId);
  }

  const hasBody = options.body !== undefined;

  if (hasBody) {
    headers['Content-Type'] = 'application/json';
  }

  const init: RequestInit = {
    method: options.method ?? 'GET',
    headers,
    credentials: 'omit',
    signal: options.signal,
  };

  if (hasBody) {
    init.body = JSON.stringify(options.body);
  }

  try {
    return await fetch(url, init);
  } catch (error) {
    if (options.signal?.aborted || isAbortError(error)) {
      throw error;
    }

    throw new ApiError({
      status: 0,
      code: 'network_error',
      message:
        error instanceof Error ? error.message : 'Network request failed',
    });
  }
}

function parseErrorBody(text: string): unknown {
  if (!text) {
    return undefined;
  }

  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
}

function errorCodeFor(status: number, body: unknown): ApiErrorCode {
  if (status === 401) {
    return 'unauthorized';
  }

  if (body && typeof body === 'object' && 'error' in body) {
    const raw = (body as { error: unknown }).error;

    if (typeof raw === 'string' && KNOWN_ERROR_CODES.has(raw as ApiErrorCode)) {
      return raw as ApiErrorCode;
    }
  }

  return 'http_error';
}

function errorMessageFor(code: ApiErrorCode, status: number): string {
  if (code === 'http_error' || code === 'validation_error') {
    return `API request failed with status ${status}`;
  }

  return code;
}

function validationMessage(error: {
  issues: Array<{ path: PropertyKey[]; message: string }>;
}): string {
  return `Response schema validation failed: ${error.issues
    .map((issue) => `${issue.path.join('.') || '(root)'}: ${issue.message}`)
    .join('; ')}`;
}

async function parseResponse<T>(
  response: Response,
  schema: ZodType<T>,
): Promise<T> {
  if (!response.ok) {
    let text = '';

    try {
      text = await response.text();
    } catch {
      text = '';
    }

    const body = parseErrorBody(text);
    const code = errorCodeFor(response.status, body);

    throw new ApiError({
      status: response.status,
      code,
      message: errorMessageFor(code, response.status),
      body,
    });
  }

  let text = '';

  try {
    text = await response.text();
  } catch {
    throw new ApiError({
      status: response.status,
      code: 'validation_error',
      message: 'Could not read response body',
    });
  }

  let body: unknown;

  try {
    body = text ? JSON.parse(text) : undefined;
  } catch {
    throw new ApiError({
      status: response.status,
      code: 'validation_error',
      message: 'Response body is not valid JSON',
      body: text,
    });
  }

  const parsed = schema.safeParse(body);

  if (!parsed.success) {
    throw new ApiError({
      status: response.status,
      code: 'validation_error',
      message: validationMessage(parsed.error),
      body,
    });
  }

  return parsed.data;
}

async function failAuth(client: AuthClient): Promise<never> {
  try {
    await client.auth.signOut({ scope: 'local' });
  } catch {
    // best-effort local sign-out; the failure handler still runs
  }

  onAuthFailure();

  throw new ApiError({
    status: 401,
    code: 'unauthorized',
    message: 'Session expired',
  });
}

export async function apiFetch<T>(
  path: string,
  options: ApiFetchOptions<T>,
): Promise<T> {
  const client = getSupabaseBrowserClient();
  const token = await readSessionToken(client);

  if (!token) {
    onAuthFailure();

    throw new ApiError({
      status: 401,
      code: 'unauthorized',
      message: 'Not authenticated',
    });
  }

  const url = requestUrl(path);
  const response = await sendRequest(url, token, options);

  if (response.status !== 401) {
    return parseResponse(response, options.schema);
  }

  const refreshed = await refreshSessionOnce(client);

  if (!refreshed.accessToken) {
    return failAuth(client);
  }

  const retry = await sendRequest(url, refreshed.accessToken, options);

  if (retry.status === 401) {
    return failAuth(client);
  }

  return parseResponse(retry, options.schema);
}
