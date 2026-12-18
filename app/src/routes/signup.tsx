import { createFileRoute } from '@tanstack/react-router';
import { type FormEvent, useState } from 'react';
import { getSupabaseBrowserClient } from '#/lib/auth/client';

function SignupPage() {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [submitted, setSubmitted] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSubmitting(true);

    try {
      const client = getSupabaseBrowserClient();
      await client.auth.signUp({
        email,
        password,
        options: {
          emailRedirectTo: `${window.location.origin}/login?verified=1`,
        },
      });
    } catch {
      // Keep the response generic so account existence is not disclosed.
    } finally {
      setSubmitting(false);
      setSubmitted(true);
    }
  };

  return (
    <main className="mx-auto max-w-sm p-6">
      <h1 className="text-center text-2xl">Create account</h1>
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

export const Route = createFileRoute('/signup')({
  component: SignupPage,
});
