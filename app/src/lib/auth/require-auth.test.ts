import { isRedirect } from '@tanstack/react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const authMocks = vi.hoisted(() => ({
  client: {
    auth: {
      getSession: vi.fn(),
    },
  },
}));

vi.mock('#/lib/auth/client', () => ({
  getSupabaseBrowserClient: () => authMocks.client,
}));

const { requireAuth } = await import('#/lib/auth/require-auth');

beforeEach(() => {
  authMocks.client.auth.getSession.mockReset();
});

describe('requireAuth', () => {
  it('redirects an unauthenticated visitor with returnTo', async () => {
    authMocks.client.auth.getSession.mockResolvedValue({
      data: { session: null },
      error: null,
    });

    const thrown = await requireAuth({
      location: { href: '/projects/acme?tab=issues' },
    }).catch((error) => error);

    expect(isRedirect(thrown)).toBe(true);
    expect((thrown as Response & { options: unknown }).options).toMatchObject({
      to: '/login',
      search: { returnTo: '/projects/acme?tab=issues' },
    });
    expect(authMocks.client.auth.getSession).toHaveBeenCalledTimes(1);
  });

  it('redirects when the session lookup errors', async () => {
    authMocks.client.auth.getSession.mockResolvedValue({
      data: { session: null },
      error: { message: 'storage failure' },
    });

    const thrown = await requireAuth({
      location: { href: '/' },
    }).catch((error) => error);

    expect(isRedirect(thrown)).toBe(true);
  });

  it('resolves for an authenticated user', async () => {
    authMocks.client.auth.getSession.mockResolvedValue({
      data: { session: { access_token: 'token' } },
      error: null,
    });

    await expect(
      requireAuth({ location: { href: '/projects/acme' } }),
    ).resolves.toBeUndefined();
    expect(authMocks.client.auth.getSession).toHaveBeenCalledTimes(1);
  });
});
