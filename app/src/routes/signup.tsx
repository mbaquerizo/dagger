import type { QueryClient } from '@tanstack/react-query';
import { useQueryClient } from '@tanstack/react-query';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { type FormEvent, useState } from 'react';
import { apiFetch } from '#/lib/api/api-fetch';
import { sessionEnvelopeSchema } from '#/lib/api/schemas';
import { sessionQueryKey } from '#/lib/api/session';
import { getSupabaseBrowserClient } from '#/lib/auth/client';

export interface SignupFormProps {
  queryClient: QueryClient;
  navigate: (href: string) => void | Promise<void>;
}

export function SignupForm({ queryClient, navigate }: SignupFormProps) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [submitted, setSubmitted] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setError(null);
    setSubmitting(true);

    try {
      const client = getSupabaseBrowserClient();
      const { data, error: signUpError } = await client.auth.signUp({
        email,
        password,
        options: {
          emailRedirectTo: `${window.location.origin}/login?verified=1`,
        },
      });

      if (signUpError) {
        setError('Unable to create account. Please try again.');
        return;
      }

      if (data.session) {
        const envelope = await apiFetch('/api/v1/session', {
          method: 'POST',
          schema: sessionEnvelopeSchema,
        });
        queryClient.setQueryData(sessionQueryKey, envelope);
        await navigate('/');
        return;
      }

      setSubmitted(true);
    } catch {
      setError('Unable to create account. Please try again.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <main className="mx-auto max-w-sm p-6">
      <h1 className="text-center text-2xl">Create account</h1>
      {error ? <p role="alert">{error}</p> : null}
      {submitted ? (
        <output>Check your email for a verification link, then sign in.</output>
      ) : (
        <form
          aria-label="Create account"
          onSubmit={handleSubmit}
          className="flex flex-col gap-2"
        >
          <label htmlFor="signup-email">Email</label>
          <input
            id="signup-email"
            name="email"
            type="email"
            autoComplete="email"
            required
            value={email}
            onChange={(event) => setEmail(event.target.value)}
          />
          <label htmlFor="signup-password">Password</label>
          <input
            id="signup-password"
            name="password"
            type="password"
            autoComplete="new-password"
            required
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          <button type="submit" disabled={submitting}>
            Create account
          </button>
        </form>
      )}
      <p className="mt-4 text-sm">
        Already have an account? <a href="/login">Sign in</a>
      </p>
    </main>
  );
}

function SignupPage() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  return (
    <SignupForm
      queryClient={queryClient}
      navigate={(href) => navigate({ href })}
    />
  );
}

export const Route = createFileRoute('/signup')({
  component: SignupPage,
});
