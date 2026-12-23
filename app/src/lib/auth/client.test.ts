import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  createBrowserClient: vi.fn(),
}));

vi.mock('@supabase/ssr', () => ({
  createBrowserClient: mocks.createBrowserClient,
}));

vi.stubEnv('VITE_API_URL', 'https://api.example.invalid');
vi.stubEnv('VITE_SUPABASE_URL', 'https://example.supabase.co');
vi.stubEnv('VITE_SUPABASE_ANON_KEY', 'anon-key');

const { getSupabaseBrowserClient, resetSupabaseBrowserClient } = await import(
  '#/lib/auth/client'
);

describe('getSupabaseBrowserClient', () => {
  beforeEach(() => {
    resetSupabaseBrowserClient();
    mocks.createBrowserClient.mockReset().mockReturnValue({ auth: {} });
  });

  afterEach(() => {
    resetSupabaseBrowserClient();
  });

  it('disables URL session detection so explicit PKCE exchanges own single-use codes', () => {
    getSupabaseBrowserClient();

    expect(mocks.createBrowserClient).toHaveBeenCalledWith(
      'https://example.supabase.co',
      'anon-key',
      { auth: { detectSessionInUrl: false } },
    );
  });

  it('reuses one browser client', () => {
    const first = getSupabaseBrowserClient();
    const second = getSupabaseBrowserClient();

    expect(second).toBe(first);
    expect(mocks.createBrowserClient).toHaveBeenCalledTimes(1);
  });
});
