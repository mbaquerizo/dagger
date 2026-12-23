import { createRouter as createTanStackRouter } from '@tanstack/react-router';
import { setupRouterSsrQueryIntegration } from '@tanstack/react-router-ssr-query';
import { getGlobalStartContext } from '@tanstack/start-client-core';
import { getContext } from './integrations/tanstack-query/root-provider';
import { routeTree } from './routeTree.gen';

function requestNonce(): string | undefined {
  if (import.meta.env.DEV) {
    return undefined;
  }

  // Matches the nonce the CSP middleware set in the request context, so the
  // router's inline hydration scripts satisfy the response's script-src.
  const context = getGlobalStartContext();
  const nonce = context && 'nonce' in context ? context.nonce : undefined;

  return typeof nonce === 'string' ? nonce : undefined;
}

export function getRouter() {
  const context = getContext();
  const nonce = requestNonce();

  const router = createTanStackRouter({
    routeTree,
    context,
    scrollRestoration: true,
    defaultPreload: 'intent',
    defaultPreloadStaleTime: 0,
    ...(nonce ? { ssr: { nonce } } : {}),
  });

  setupRouterSsrQueryIntegration({ router, queryClient: context.queryClient });

  return router;
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof getRouter>;
  }
}
