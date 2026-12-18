import process from 'node:process';
import { type CookieMethodsServer, createServerClient } from '@supabase/ssr';
import type { SupabaseClient } from '@supabase/supabase-js';

export interface ServerSupabaseConfig {
  supabaseUrl: string;
  supabaseAnonKey: string;
}

export function readServerSupabaseConfig(): ServerSupabaseConfig {
  const supabaseUrl =
    process.env.SUPABASE_URL || import.meta.env.VITE_SUPABASE_URL;
  const supabaseAnonKey =
    process.env.SUPABASE_ANON_KEY || import.meta.env.VITE_SUPABASE_ANON_KEY;

  if (!supabaseUrl || !supabaseAnonKey) {
    throw new Error('Missing SUPABASE_URL or SUPABASE_ANON_KEY');
  }

  return { supabaseUrl, supabaseAnonKey };
}

export function createSupabaseServerClient(
  cookies: CookieMethodsServer,
): SupabaseClient {
  const { supabaseUrl, supabaseAnonKey } = readServerSupabaseConfig();

  return createServerClient(supabaseUrl, supabaseAnonKey, { cookies });
}
