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
      signUp: vi.fn(),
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

const { SignupForm } = await import('#/routes/signup');

const ENVELOPE: SessionEnvelope = {
  user: { id: 1, email: 'ada@example.com', name: 'Ada', avatarUrl: '' },
  workspace: { id: 2, slug: 'ada', name: 'Ada', role: 'admin' },
  projects: [],
};

function fillAndSubmit() {
  fireEvent.change(screen.getByLabelText('Email'), {
    target: { value: 'ada@example.com' },
  });
  fireEvent.change(screen.getByLabelText('Password'), {
    target: { value: 'correct-horse' },
  });
  fireEvent.submit(screen.getByRole('form', { name: 'Create account' }));
}

beforeEach(() => {
  mocks.client.auth.signUp.mockReset();
  mocks.apiFetch.mockReset();
});

afterEach(() => {
  cleanup();
});

describe('SignupForm', () => {
  it('renders the email and password fields', () => {
    render(<SignupForm queryClient={new QueryClient()} navigate={vi.fn()} />);

    expect(screen.getByLabelText('Email')).toBeInTheDocument();
    expect(screen.getByLabelText('Password')).toBeInTheDocument();
  });

  it('shows a verification message when signUp has no session', async () => {
    mocks.client.auth.signUp.mockResolvedValue({
      data: { user: { id: 'u1' }, session: null },
      error: null,
    });
    const queryClient = new QueryClient();

    render(<SignupForm queryClient={queryClient} navigate={vi.fn()} />);
    fillAndSubmit();

    expect(
      await screen.findByText(/check your email for a verification link/i),
    ).toBeInTheDocument();
    expect(mocks.client.auth.signUp).toHaveBeenCalledWith({
      email: 'ada@example.com',
      password: 'correct-horse',
      options: {
        emailRedirectTo: `${window.location.origin}/login?verified=1`,
      },
    });
    expect(mocks.apiFetch).not.toHaveBeenCalled();
  });

  it('shows a generic failure and stays on the form when signUp errors', async () => {
    mocks.client.auth.signUp.mockResolvedValue({
      data: { user: null, session: null },
      error: { message: 'User already registered' },
    });
    const queryClient = new QueryClient();

    render(<SignupForm queryClient={queryClient} navigate={vi.fn()} />);
    fillAndSubmit();

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Unable to create account. Please try again.',
    );
    expect(
      screen.queryByText(/check your email for a verification link/i),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole('form', { name: 'Create account' }),
    ).toBeInTheDocument();
    expect(mocks.apiFetch).not.toHaveBeenCalled();
  });

  it('shows a generic failure when signUp throws', async () => {
    mocks.client.auth.signUp.mockRejectedValue(new Error('network down'));

    render(<SignupForm queryClient={new QueryClient()} navigate={vi.fn()} />);
    fillAndSubmit();

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Unable to create account. Please try again.',
    );
  });

  it('provisions the session and navigates when confirmation is disabled', async () => {
    mocks.client.auth.signUp.mockResolvedValue({
      data: {
        user: { id: 'u1' },
        session: { access_token: 'token' },
      },
      error: null,
    });
    mocks.apiFetch.mockResolvedValue(ENVELOPE);
    const queryClient = new QueryClient();
    const navigate = vi.fn();

    render(<SignupForm queryClient={queryClient} navigate={navigate} />);
    fillAndSubmit();

    await waitFor(() => expect(navigate).toHaveBeenCalledWith('/'));
    expect(mocks.apiFetch).toHaveBeenCalledWith('/api/v1/session', {
      method: 'POST',
      schema: expect.anything(),
    });
    expect(queryClient.getQueryData(sessionQueryKey)).toEqual(ENVELOPE);
  });
});
