import { createMiddleware, createStart } from '@tanstack/react-start';
import { config } from '#/lib/config';
import { buildCsp } from '#/lib/security/csp';

const dev = import.meta.env.DEV;

const securityHeaders = createMiddleware().server(async ({ next }) => {
  const nonce = crypto.randomUUID();
  const result = await next({ context: { nonce } });
  const response = result.response;
  const contentSecurityPolicy = buildCsp({
    apiUrl: config.apiUrl,
    supabaseUrl: config.supabaseUrl,
    dev,
    nonce: dev ? undefined : nonce,
  });

  try {
    response.headers.set('Content-Security-Policy', contentSecurityPolicy);
    return result;
  } catch {
    const headers = new Headers(response.headers);
    headers.set('Content-Security-Policy', contentSecurityPolicy);

    return {
      ...result,
      response: new Response(response.body, {
        status: response.status,
        statusText: response.statusText,
        headers,
      }),
    };
  }
});

export const startInstance = createStart(() => ({
  defaultSsr: false,
  requestMiddleware: [securityHeaders],
}));
