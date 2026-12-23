import type { QueryClient } from '@tanstack/react-query';
import { useQueryClient } from '@tanstack/react-query';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { type FormEvent, useState } from 'react';
import { apiFetch } from '#/lib/api/api-fetch';
import { sessionEnvelopeSchema } from '#/lib/api/schemas';
import { sessionQueryKey } from '#/lib/api/session';
import { getSupabaseBrowserClient } from '#/lib/auth/client';
import { safeReturnTo } from '#/lib/auth/return-to';

export interface LoginSearch {
  returnTo?: string;
  verified?: boolean;
  error?: string;
}

export function validateLoginSearch(
  search: Record<string, unknown>,
): LoginSearch {
  const returnTo =
    typeof search.returnTo === 'string' && search.returnTo
      ? search.returnTo
      : undefined;
  const verified =
    search.verified === true ||
    search.verified === 'true' ||
    search.verified === '1' ||
    search.verified === 1;
  const error =
    typeof search.error === 'string' && search.error ? search.error : undefined;

  return {
    ...(returnTo ? { returnTo } : {}),
    ...(verified ? { verified: true } : {}),
    ...(error ? { error } : {}),
  };
}

export interface LoginFormProps {
  returnTo?: string;
  verified?: boolean;
  initialError?: string;
  queryClient: QueryClient;
  navigate: (href: string) => void | Promise<void>;
}

export function LoginForm({
  returnTo,
  verified,
  initialError,
  queryClient,
  navigate,
}: LoginFormProps) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(initialError ?? null);
  const [submitting, setSubmitting] = useState(false);

  const handleEmailSignIn = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setError(null);
    setSubmitting(true);

    try {
      const client = getSupabaseBrowserClient();
      const { error: signInError } = await client.auth.signInWithPassword({
        email,
        password,
      });

      if (signInError) {
        setError(signInError.message || 'Unable to sign in');
        return;
      }

      const envelope = await apiFetch('/api/v1/session', {
        method: 'POST',
        schema: sessionEnvelopeSchema,
      });
      queryClient.setQueryData(sessionQueryKey, envelope);
      await navigate(safeReturnTo(returnTo, '/'));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to sign in');
    } finally {
      setSubmitting(false);
    }
  };

  const handleGithubSignIn = async () => {
    setError(null);
    setSubmitting(true);

    try {
      const client = getSupabaseBrowserClient();
      const redirectTo = `${window.location.origin}/auth/callback?returnTo=${encodeURIComponent(safeReturnTo(returnTo, '/'))}`;
      const { error: oauthError } = await client.auth.signInWithOAuth({
        provider: 'github',
        options: { redirectTo },
      });

      if (oauthError) {
        setError(oauthError.message || 'Unable to start GitHub sign-in');
        setSubmitting(false);
      }
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Unable to start GitHub sign-in',
      );
      setSubmitting(false);
    }
  };

  return (
    <main className="mx-auto max-w-sm p-6">
      <h1 className="text-center text-2xl">Sign in</h1>
      {verified ? <output>Email verified. Sign in to continue.</output> : null}
      {error ? <p role="alert">{error}</p> : null}
      <button
        type="button"
        onClick={handleGithubSignIn}
        disabled={submitting}
        className="w-full"
      >
        Continue with GitHub
      </button>
      <form
        aria-label="Sign in with email"
        onSubmit={handleEmailSignIn}
        className="mt-4 flex flex-col gap-2"
      >
        <label htmlFor="login-email">Email</label>
        <input
          id="login-email"
          name="email"
          type="email"
          autoComplete="email"
          required
          value={email}
          onChange={(event) => setEmail(event.target.value)}
        />
        <label htmlFor="login-password">Password</label>
        <input
          id="login-password"
          name="password"
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(event) => setPassword(event.target.value)}
        />
        <button type="submit" disabled={submitting}>
          Sign in
        </button>
      </form>
      <p className="mt-4 text-sm">
        <a href="/signup">Create an account</a> ·{' '}
        <a href="/reset-password">Forgot password?</a>
      </p>
    </main>
  );
}

function LoginPage() {
  const search = Route.useSearch();
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  return (
    <LoginForm
      returnTo={search.returnTo}
      verified={search.verified}
      initialError={
        search.error ? 'Sign in failed. Please try again.' : undefined
      }
      queryClient={queryClient}
      navigate={(href) => navigate({ href })}
    />
  );
}

export const Route = createFileRoute('/login')({
  ssr: true,
  validateSearch: validateLoginSearch,
  component: LoginPage,
});
