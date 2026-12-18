import { createFileRoute } from '@tanstack/react-router';

function AuthCallbackPage() {
  return (
    <main className="mx-auto max-w-sm p-6">
      <h1 className="text-center text-2xl">Signing in…</h1>
      <p>
        Completing sign-in. You can close this page if it does not redirect.
      </p>
    </main>
  );
}

export const Route = createFileRoute('/auth/callback')({
  ssr: true,
  server: {
    handlers: {
      GET: async ({ request }) => {
        const url = new URL(request.url);
        const code = url.searchParams.get('code');
        const returnTo = url.searchParams.get('returnTo');

        const [
          { deleteCookie, getCookies, setCookie, setResponseHeader },
          { completeOAuthCallback, createServerCookieAdapter },
          { createSupabaseServerClient },
        ] = await Promise.all([
          import('@tanstack/react-start/server'),
          import('#/lib/auth/oauth-callback'),
          import('#/lib/auth/server-client'),
        ]);

        const cookies = createServerCookieAdapter({
          getCookies,
          setCookie: (name, value, options) => setCookie(name, value, options),
          deleteCookie: (name, options) => deleteCookie(name, options),
          setHeader: (name, value) => setResponseHeader(name, value),
        });
        const client = createSupabaseServerClient(cookies);
        const result = await completeOAuthCallback({
          code,
          returnTo,
          origin: url.origin,
          client,
        });

        return new Response(null, {
          status: result.status,
          headers: { Location: result.location },
        });
      },
    },
  },
  component: AuthCallbackPage,
});
