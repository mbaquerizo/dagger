export type AuthFailureHandler = (returnTo: string) => void;

let handler: AuthFailureHandler | undefined;
let fired = false;

function currentReturnTo(): string {
  if (typeof window === 'undefined') {
    return '/';
  }

  return `${window.location.pathname}${window.location.search}`;
}

export function loginUrlFor(returnTo: string): string {
  if (
    returnTo === '/login' ||
    returnTo.startsWith('/login?') ||
    returnTo.startsWith('/login/')
  ) {
    return '/login';
  }

  return `/login?returnTo=${encodeURIComponent(returnTo || '/')}`;
}

function defaultHandler(returnTo: string): void {
  if (typeof window === 'undefined') {
    return;
  }

  window.location.assign(loginUrlFor(returnTo));
}

export function setAuthFailureHandler(next?: AuthFailureHandler): void {
  handler = next;
  fired = false;
}

export function resetAuthFailureGuard(): void {
  fired = false;
}

export function onAuthFailure(): void {
  if (fired) {
    return;
  }

  fired = true;

  const returnTo = currentReturnTo();

  if (handler) {
    handler(returnTo);
    return;
  }

  defaultHandler(returnTo);
}
