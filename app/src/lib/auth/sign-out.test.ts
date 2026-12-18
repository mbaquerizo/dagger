import { describe, expect, it, vi } from 'vitest';
import { performSignOut } from '#/lib/auth/sign-out';

describe('performSignOut', () => {
  it('signs out globally, clears the query cache and navigates to login', async () => {
    const order: string[] = [];
    const client = {
      auth: {
        signOut: vi.fn(async () => {
          order.push('signOut');
          return { error: null };
        }),
      },
    };
    const queryClient = {
      clear: vi.fn(() => {
        order.push('clear');
      }),
    };
    const navigate = vi.fn((to: string) => {
      order.push(`navigate:${to}`);
    });

    await performSignOut({ client, queryClient, navigate });

    expect(client.auth.signOut).toHaveBeenCalledWith({ scope: 'global' });
    expect(order).toEqual(['signOut', 'clear', 'navigate:/login']);
    expect(navigate).toHaveBeenCalledWith('/login');
  });

  it('clears the query cache and navigates even if signOut rejects', async () => {
    const client = {
      auth: {
        signOut: vi.fn().mockRejectedValue(new Error('network')),
      },
    };
    const queryClient = { clear: vi.fn() };
    const navigate = vi.fn();

    await expect(
      performSignOut({ client, queryClient, navigate }),
    ).resolves.toBeUndefined();

    expect(queryClient.clear).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledWith('/login');
  });
});
