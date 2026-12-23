import { describe, expect, it, vi } from 'vitest';
import {
  completeOAuthCallback,
  createServerCookieAdapter,
} from '#/lib/auth/oauth-callback';

function fakeClient(exchange: (code: string) => Promise<{ error: unknown }>) {
  return {
    auth: {
      exchangeCodeForSession: vi.fn(exchange),
    },
  };
}

describe('completeOAuthCallback', () => {
  it('exchanges the code and returns a 303 to returnTo', async () => {
    const client = fakeClient(async () => ({ error: null }));

    const result = await completeOAuthCallback({
      code: 'auth-code',
      returnTo: '/projects/acme',
      origin: 'https://app.example.com',
      client,
    });

    expect(result).toEqual({ status: 303, location: '/projects/acme' });
    expect(client.auth.exchangeCodeForSession).toHaveBeenCalledWith(
      'auth-code',
    );
  });

  it('redirects to login with an error when code is missing', async () => {
    const client = fakeClient(async () => ({ error: null }));

    const result = await completeOAuthCallback({
      code: null,
      returnTo: '/projects/acme',
      origin: 'https://app.example.com',
      client,
    });

    expect(result.status).toBe(303);
    expect(result.location).toBe(
      '/login?error=missing_code&returnTo=%2Fprojects%2Facme',
    );
    expect(client.auth.exchangeCodeForSession).not.toHaveBeenCalled();
  });

  it('redirects to login with an error when exchange fails', async () => {
    const client = fakeClient(async () => ({
      error: { message: 'bad code' },
    }));

    const result = await completeOAuthCallback({
      code: 'auth-code',
      returnTo: '/projects/acme',
      origin: 'https://app.example.com',
      client,
    });

    expect(result.status).toBe(303);
    expect(result.location).toBe(
      '/login?error=exchange_failed&returnTo=%2Fprojects%2Facme',
    );
  });

  it('redirects to login when exchange throws', async () => {
    const client = fakeClient(async () => {
      throw new Error('network');
    });

    const result = await completeOAuthCallback({
      code: 'auth-code',
      returnTo: '/projects/acme',
      origin: 'https://app.example.com',
      client,
    });

    expect(result).toEqual({
      status: 303,
      location: '/login?error=exchange_failed&returnTo=%2Fprojects%2Facme',
    });
  });

  it('drops a missing or unsafe returnTo on error redirects', async () => {
    const client = fakeClient(async () => ({
      error: { message: 'bad code' },
    }));

    const rootResult = await completeOAuthCallback({
      code: 'auth-code',
      returnTo: '/',
      origin: 'https://app.example.com',
      client,
    });
    const unsafeResult = await completeOAuthCallback({
      code: 'auth-code',
      returnTo: 'https://evil.example/steal',
      origin: 'https://app.example.com',
      client,
    });

    expect(rootResult.location).toBe('/login?error=exchange_failed');
    expect(unsafeResult.location).toBe('/login?error=exchange_failed');
  });

  it.each([
    'https://evil.example/steal',
    '//evil.example/steal',
    '/\\evil.example',
  ])('falls back to / for open-redirect returnTo %s', async (returnTo) => {
    const client = fakeClient(async () => ({ error: null }));

    const result = await completeOAuthCallback({
      code: 'auth-code',
      returnTo,
      origin: 'https://app.example.com',
      client,
    });

    expect(result).toEqual({ status: 303, location: '/' });
  });
});

describe('createServerCookieAdapter', () => {
  it('reads cookies and preserves per-cookie options when setting', async () => {
    const getCookies = vi.fn(() => ({
      'sb-access-token': 'encoded-value',
      'other-cookie': 'x',
    }));
    const setCookie = vi.fn();
    const deleteCookie = vi.fn();
    const setHeader = vi.fn();

    const adapter = createServerCookieAdapter({
      getCookies,
      setCookie,
      deleteCookie,
      setHeader,
    });

    await expect(adapter.getAll()).resolves.toEqual([
      { name: 'sb-access-token', value: 'encoded-value' },
      { name: 'other-cookie', value: 'x' },
    ]);

    const sessionOptions = {
      path: '/',
      sameSite: 'lax' as const,
      httpOnly: false,
      secure: true,
      maxAge: 3600,
    };
    const removeOptions = {
      path: '/',
      sameSite: 'lax' as const,
      httpOnly: false,
      secure: true,
      maxAge: 0,
    };

    await adapter.setAll(
      [
        {
          name: 'sb-access-token',
          value: 'new-value',
          options: sessionOptions,
        },
        { name: 'sb-stale', value: '', options: removeOptions },
      ],
      { 'Cache-Control': 'private, no-store' },
    );

    expect(setCookie).toHaveBeenCalledWith(
      'sb-access-token',
      'new-value',
      sessionOptions,
    );
    expect(deleteCookie).toHaveBeenCalledWith('sb-stale', removeOptions);
    expect(setHeader).toHaveBeenCalledWith(
      'Cache-Control',
      'private, no-store',
    );
  });
});
