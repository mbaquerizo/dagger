import type { Session } from '@supabase/supabase-js';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, cleanup, render, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

type AuthCallback = (event: string, session: Session | null) => void;

const mocks = vi.hoisted(() => ({
  navigate: vi.fn(),
  client: {
    auth: {
      getSession: vi.fn(),
      onAuthStateChange: vi.fn(),
    },
  },
}));

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => mocks.navigate,
}));

vi.mock('#/lib/auth/client', () => ({
  getSupabaseBrowserClient: () => mocks.client,
}));

const { AuthProvider } = await import('#/lib/auth/auth-provider');

function makeSession(userId: string): Session {
  return {
    access_token: `token-${userId}`,
    refresh_token: `refresh-${userId}`,
    expires_in: 3600,
    expires_at: 0,
    token_type: 'bearer',
    user: { id: userId },
  } as unknown as Session;
}

function renderProvider(queryClient: QueryClient) {
  return render(
    <QueryClientProvider client={queryClient}>
      <AuthProvider>
        <div />
      </AuthProvider>
    </QueryClientProvider>,
  );
}

let callback: AuthCallback;

beforeEach(() => {
  mocks.navigate.mockReset();
  mocks.client.auth.getSession.mockReset().mockResolvedValue({
    data: { session: null },
    error: null,
  });
  mocks.client.auth.onAuthStateChange
    .mockReset()
    .mockImplementation((listener: AuthCallback) => {
      callback = listener;
      return {
        data: { subscription: { unsubscribe: vi.fn() } },
      };
    });
});

afterEach(() => {
  cleanup();
});

describe('AuthProvider query cache', () => {
  it('clears cached queries when a different user signs in', async () => {
    const queryClient = new QueryClient();
    renderProvider(queryClient);

    await waitFor(() =>
      expect(mocks.client.auth.onAuthStateChange).toHaveBeenCalledTimes(1),
    );

    await act(async () => {
      callback('SIGNED_IN', makeSession('user-a'));
    });
    queryClient.setQueryData(['profile'], { name: 'Ada' });

    await act(async () => {
      callback('SIGNED_IN', makeSession('user-b'));
    });

    expect(queryClient.getQueryData(['profile'])).toBeUndefined();
  });

  it('clears cached queries when recovery switches users', async () => {
    const queryClient = new QueryClient();
    renderProvider(queryClient);

    await waitFor(() =>
      expect(mocks.client.auth.onAuthStateChange).toHaveBeenCalledTimes(1),
    );

    await act(async () => {
      callback('SIGNED_IN', makeSession('user-a'));
    });
    queryClient.setQueryData(['session'], { userId: 'user-a' });

    await act(async () => {
      callback('PASSWORD_RECOVERY', makeSession('user-b'));
    });

    expect(queryClient.getQueryData(['session'])).toBeUndefined();
  });

  it('keeps cached queries for the same authenticated user', async () => {
    const queryClient = new QueryClient();
    renderProvider(queryClient);

    await waitFor(() =>
      expect(mocks.client.auth.onAuthStateChange).toHaveBeenCalledTimes(1),
    );

    await act(async () => {
      callback('SIGNED_IN', makeSession('user-a'));
    });
    queryClient.setQueryData(['profile'], { name: 'Ada' });

    await act(async () => {
      callback('TOKEN_REFRESHED', makeSession('user-a'));
    });

    expect(queryClient.getQueryData(['profile'])).toEqual({ name: 'Ada' });
  });
});
