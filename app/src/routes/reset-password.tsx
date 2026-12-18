import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { type FormEvent, useEffect, useRef, useState } from 'react';
import { getSupabaseBrowserClient } from '#/lib/auth/client';

export interface ResetPasswordSearch {
  code?: string;
}

export function validateResetPasswordSearch(
  search: Record<string, unknown>,
): ResetPasswordSearch {
  return typeof search.code === 'string' && search.code
    ? { code: search.code }
    : {};
}

type RecoveryStatus = 'idle' | 'exchanging' | 'ready' | 'error';

function ResetPasswordPage() {
  const search = Route.useSearch();
  const navigate = useNavigate();
  const code = search.code;
  const exchangeStarted = useRef(false);

  const [status, setStatus] = useState<RecoveryStatus>(
    code ? 'exchanging' : 'idle',
  );
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!code) {
      return;
    }

    if (exchangeStarted.current) {
      return;
    }

    exchangeStarted.current = true;

    const client = getSupabaseBrowserClient();

    client.auth
      .exchangeCodeForSession(code)
      .then(({ error: exchangeError }) => {
        if (exchangeError) {
          setError('This reset link is invalid or has expired.');
          setStatus('error');
          return;
        }

        setStatus('ready');
      })
      .catch(() => {
        setError('This reset link is invalid or has expired.');
        setStatus('error');
      });
  }, [code]);

  const handleRequestReset = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSubmitting(true);
    setError(null);

    try {
      const client = getSupabaseBrowserClient();
      await client.auth.resetPasswordForEmail(email, {
        redirectTo: `${window.location.origin}/reset-password`,
      });
    } catch {
      // Keep the response generic so account existence is not disclosed.
    } finally {
      setSubmitting(false);
      setMessage('If an account exists for that email, check your inbox.');
    }
  };

  const handleSetPassword = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSubmitting(true);
    setError(null);

    try {
      const client = getSupabaseBrowserClient();
      const { error: updateError } = await client.auth.updateUser({
        password,
      });

      if (updateError) {
        setError(updateError.message || 'Unable to update password');
        return;
      }

      await navigate({ to: '/' });
    } catch (caught) {
      setError(
        caught instanceof Error ? caught.message : 'Unable to update password',
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <main className="mx-auto max-w-sm p-6">
      <h1 className="text-center text-2xl">Reset password</h1>
      {error ? <p role="alert">{error}</p> : null}
      {status === 'exchanging' ? <p>Verifying reset link…</p> : null}
      {status === 'error' ? (
        <p>
          <a href="/reset-password">Request a new reset link</a>
        </p>
      ) : null}
      {status === 'ready' ? (
        <form
          aria-label="Set new password"
          onSubmit={handleSetPassword}
          className="flex flex-col gap-2"
        >
          <label htmlFor="new-password">New password</label>
          <input
            id="new-password"
            name="password"
            type="password"
            autoComplete="new-password"
            required
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          <button type="submit" disabled={submitting}>
            Set new password
          </button>
        </form>
      ) : null}
      {status === 'idle' ? (
        <>
          {message ? <output>{message}</output> : null}
          <form
            aria-label="Request password reset"
            onSubmit={handleRequestReset}
            className="flex flex-col gap-2"
          >
            <label htmlFor="reset-email">Email</label>
            <input
              id="reset-email"
              name="email"
              type="email"
              autoComplete="email"
              required
              value={email}
              onChange={(event) => setEmail(event.target.value)}
            />
            <button type="submit" disabled={submitting}>
              Send reset link
            </button>
          </form>
        </>
      ) : null}
      <p className="mt-4 text-sm">
        <a href="/login">Back to sign in</a>
      </p>
    </main>
  );
}

export const Route = createFileRoute('/reset-password')({
  validateSearch: validateResetPasswordSearch,
  component: ResetPasswordPage,
});
