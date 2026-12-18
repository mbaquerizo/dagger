import { QueryClient } from '@tanstack/react-query';
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SessionEnvelope } from '#/lib/api/schemas';
import { sessionQueryKey } from '#/lib/api/session';

const mocks = vi.hoisted(() => ({
  client: {
    auth: {
      signInWithPassword: vi.fn(),
      signInWithOAuth: vi.fn(),
    },
  },
  apiFetch: vi.fn(),
}));

vi.mock('#/lib/auth/client', () => ({
  getSupabaseBrowserClient: () => mocks.client,
}));

vi.mock('#/lib/api/api-fetch', () => ({
  apiFetch: mocks.apiFetch,
}));

const { LoginForm } = await import('#/routes/login');

const ENVELOPE: SessionEnvelope = {
  user: { id: 1, email: 'ada@example.com', name: 'Ada', avatarUrl: '' },
  workspace: { id: 2, slug: 'ada', name: 'Ada', role: 'admin' },
  projects: [],
};

beforeEach(() => {
  mocks.client.auth.signInWithPassword.mockReset();
  mocks.client.auth.signInWithOAuth.mockReset();
  mocks.apiFetch.mockReset();
});

afterEach(() => {
  cleanup();
});

describe('LoginForm', () => {
  it('renders the GitHub button and email/password fields', () => {
    const queryClient = new QueryClient();

    render(<LoginForm queryClient={queryClient} navigate={vi.fn()} />);

    expect(
      screen.getByRole('button', { name: /continue with github/i }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Email')).toBeInTheDocument();
    expect(screen.getByLabelText('Password')).toBeInTheDocument();
  });

  it('calls signInWithPassword on submit and prevents native submission', async () => {
    mocks.client.auth.signInWithPassword.mockResolvedValue({
      data: { user: null, session: null },
      error: { message: 'Invalid login credentials' },
    });
    const queryClient = new QueryClient();

    render(<LoginForm queryClient={queryClient} navigate={vi.fn()} />);

    fireEvent.change(screen.getByLabelText('Email'), {
      target: { value: 'ada@example.com' },
    });
    fireEvent.change(screen.getByLabelText('Password'), {
      target: { value: 'correct-horse' },
    });

    const form = screen.getByRole('form', { name: 'Sign in with email' });
    const notPrevented = fireEvent.submit(form);

    expect(notPrevented).toBe(false);

    await waitFor(() =>
      expect(mocks.client.auth.signInWithPassword).toHaveBeenCalledWith({
        email: 'ada@example.com',
        password: 'correct-horse',
      }),
    );
    expect(mocks.apiFetch).not.toHaveBeenCalled();
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Invalid login credentials',
    );
  });

  it('provisions the session, caches it and navigates to returnTo', async () => {
    mocks.client.auth.signInWithPassword.mockResolvedValue({
      data: { user: { id: 'u1' }, session: { access_token: 'token' } },
      error: null,
    });
    mocks.apiFetch.mockResolvedValue(ENVELOPE);
    const queryClient = new QueryClient();
    const navigate = vi.fn();

    render(
      <LoginForm
        returnTo="/projects/acme"
        queryClient={queryClient}
        navigate={navigate}
      />,
    );

    fireEvent.change(screen.getByLabelText('Email'), {
      target: { value: 'ada@example.com' },
    });
    fireEvent.change(screen.getByLabelText('Password'), {
      target: { value: 'correct-horse' },
    });
    fireEvent.submit(screen.getByRole('form', { name: 'Sign in with email' }));

    await waitFor(() =>
      expect(navigate).toHaveBeenCalledWith('/projects/acme'),
    );
    expect(mocks.apiFetch).toHaveBeenCalledWith('/api/v1/session', {
      method: 'POST',
      schema: expect.anything(),
    });
    expect(queryClient.getQueryData(sessionQueryKey)).toEqual(ENVELOPE);
  });

  it('falls back to / when returnTo is unsafe', async () => {
    mocks.client.auth.signInWithPassword.mockResolvedValue({
      data: { user: { id: 'u1' }, session: { access_token: 'token' } },
      error: null,
    });
    mocks.apiFetch.mockResolvedValue(ENVELOPE);
    const queryClient = new QueryClient();
    const navigate = vi.fn();

    render(
      <LoginForm
        returnTo="https://evil.example"
        queryClient={queryClient}
        navigate={navigate}
      />,
    );

    fireEvent.change(screen.getByLabelText('Email'), {
      target: { value: 'ada@example.com' },
    });
    fireEvent.change(screen.getByLabelText('Password'), {
      target: { value: 'correct-horse' },
    });
    fireEvent.submit(screen.getByRole('form', { name: 'Sign in with email' }));

    await waitFor(() => expect(navigate).toHaveBeenCalledWith('/'));
  });
});
