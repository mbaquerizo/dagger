import { redirect } from '@tanstack/react-router';
import { getSupabaseBrowserClient } from './client';

export interface RequireAuthOptions {
  location: { href: string };
}

export async function requireAuth({
  location,
}: RequireAuthOptions): Promise<void> {
  const client = getSupabaseBrowserClient();
  let authenticated = false;

  try {
    const { data, error } = await client.auth.getSession();
    authenticated = !error && Boolean(data.session);
  } catch {
    authenticated = false;
  }

  if (!authenticated) {
    throw redirect({
      to: '/login',
      search: { returnTo: location.href },
    });
  }
}
