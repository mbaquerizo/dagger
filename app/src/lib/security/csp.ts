export interface CspOptions {
  apiUrl: string;
  supabaseUrl: string;
  dev: boolean;
}

function originOf(url: string): string {
  try {
    return new URL(url).origin;
  } catch {
    throw new Error(`Invalid URL for CSP: ${url}`);
  }
}

export function buildCsp({ apiUrl, supabaseUrl, dev }: CspOptions): string {
  const apiOrigin = originOf(apiUrl);
  const supabaseOrigin = originOf(supabaseUrl);

  const scriptSrc = dev ? "'self' 'unsafe-inline' 'unsafe-eval'" : "'self'";
  const connectSrc = [
    "'self'",
    apiOrigin,
    supabaseOrigin,
    ...(dev ? ['ws:', 'wss:'] : []),
  ].join(' ');

  const directives: Array<[string, string]> = [
    ['default-src', "'self'"],
    ['base-uri', "'none'"],
    ['frame-ancestors', "'none'"],
    ['form-action', "'none'"],
    ['object-src', "'none'"],
    ['script-src', scriptSrc],
    ['style-src', "'self' 'unsafe-inline'"],
    ['img-src', "'self' data:"],
    ['font-src', "'self' data:"],
    ['connect-src', connectSrc],
  ];

  return directives.map(([name, value]) => `${name} ${value}`).join('; ');
}
