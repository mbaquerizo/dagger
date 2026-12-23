import type { CookieOptions } from '@supabase/ssr';
import { safeReturnTo } from './return-to';

export interface OAuthCallbackClient {
  auth: {
    exchangeCodeForSession(
      code: string,
    ): Promise<{ error: unknown } | { error: null }>;
  };
}

export interface CompleteOAuthCallbackOptions {
  code: string | null | undefined;
  returnTo: string | null | undefined;
  origin: string;
  client: OAuthCallbackClient;
}

export interface OAuthCallbackResult {
  status: 303;
  location: string;
}

export interface ServerCookieAdapterDeps {
  getCookies: () => Record<string, string>;
  setCookie: (name: string, value: string, options: CookieOptions) => void;
  deleteCookie: (name: string, options: CookieOptions) => void;
  setHeader?: (name: string, value: string) => void;
}

export interface ServerCookieAdapter {
  getAll: () => Promise<Array<{ name: string; value: string }>>;
  setAll: (
    cookies: Array<{ name: string; value: string; options: CookieOptions }>,
    headers?: Record<string, string>,
  ) => Promise<void>;
}

function loginErrorLocation(
  origin: string,
  error: string,
  returnTo: string,
): string {
  const params = new URLSearchParams({ error });

  if (returnTo !== '/') {
    params.set('returnTo', returnTo);
  }

  try {
    const url = new URL('/login', origin || 'http://localhost');
    url.search = params.toString();
    return `${url.pathname}${url.search}`;
  } catch {
    return `/login?${params.toString()}`;
  }
}

export async function completeOAuthCallback({
  code,
  returnTo,
  origin,
  client,
}: CompleteOAuthCallbackOptions): Promise<OAuthCallbackResult> {
  const destination = safeReturnTo(returnTo, '/');

  if (!code) {
    return {
      status: 303,
      location: loginErrorLocation(origin, 'missing_code', destination),
    };
  }

  try {
    const { error } = await client.auth.exchangeCodeForSession(code);

    if (error) {
      return {
        status: 303,
        location: loginErrorLocation(origin, 'exchange_failed', destination),
      };
    }
  } catch {
    return {
      status: 303,
      location: loginErrorLocation(origin, 'exchange_failed', destination),
    };
  }

  return { status: 303, location: destination };
}

export function createServerCookieAdapter({
  getCookies,
  setCookie,
  deleteCookie,
  setHeader,
}: ServerCookieAdapterDeps): ServerCookieAdapter {
  return {
    async getAll() {
      return Object.entries(getCookies()).map(([name, value]) => ({
        name,
        value,
      }));
    },
    async setAll(cookies, headers = {}) {
      for (const { name, value, options } of cookies) {
        if (value) {
          setCookie(name, value, options);
        } else {
          deleteCookie(name, options);
        }
      }

      if (setHeader) {
        for (const [name, value] of Object.entries(headers)) {
          setHeader(name, value);
        }
      }
    },
  };
}
