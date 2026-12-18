import { createFileRoute, Outlet } from '@tanstack/react-router';
import { sessionQueryOptions } from '#/lib/api/session';
import { requireAuth } from '#/lib/auth/require-auth';

export const Route = createFileRoute('/_authed')({
  beforeLoad: ({ location }) => requireAuth({ location }),
  loader: ({ context }) =>
    context.queryClient.ensureQueryData(sessionQueryOptions),
  component: AuthedLayout,
});

function AuthedLayout() {
  return <Outlet />;
}
