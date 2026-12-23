import { createBrowserClient } from '@supabase/ssr';
import type { SupabaseClient } from '@supabase/supabase-js';
import { config } from '#/lib/config';

let browserClient: SupabaseClient | undefined;

export function getSupabaseBrowserClient(): SupabaseClient {
  if (typeof window === 'undefined') {
    throw new Error('Supabase browser client requires a window');
  }

  if (!browserClient) {
    browserClient = createBrowserClient(
      config.supabaseUrl,
      config.supabaseAnonKey,
      {
        auth: {
          // Callback routes exchange single-use PKCE codes explicitly; URL
          // auto-detection would consume the recovery code before they run.
          detectSessionInUrl: false,
        },
      },
    );
  }

  return browserClient;
}

export function resetSupabaseBrowserClient(): void {
  browserClient = undefined;
}
