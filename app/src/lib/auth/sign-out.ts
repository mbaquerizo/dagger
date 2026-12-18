import type { QueryClient } from '@tanstack/react-query';

export interface SignOutClient {
  auth: {
    signOut(options: { scope: 'global' }): Promise<unknown>;
  };
}

type QueryClientLike = Pick<QueryClient, 'clear'>;

export type SignOutNavigate = (to: string) => void | Promise<void>;

export interface PerformSignOutOptions {
  client: SignOutClient;
  queryClient: QueryClientLike;
  navigate: SignOutNavigate;
}

export async function performSignOut({
  client,
  queryClient,
  navigate,
}: PerformSignOutOptions): Promise<void> {
  try {
    await client.auth.signOut({ scope: 'global' });
  } catch {
    // Revoking server-side sessions is best effort; local state still clears.
  } finally {
    queryClient.clear();
  }

  await navigate('/login');
}
