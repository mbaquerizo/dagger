import type { Session, User } from '@supabase/supabase-js';
import { useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react';
import {
  loginUrlFor,
  resetAuthFailureGuard,
  setAuthFailureHandler,
} from './auth-failure';
import { getSupabaseBrowserClient } from './client';
import { performSignOut } from './sign-out';

export type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated';

export interface AuthContextValue {
  user: User | null;
  session: Session | null;
  status: AuthStatus;
  signOut: () => Promise<void>;
}

interface AuthState {
  user: User | null;
  session: Session | null;
  status: AuthStatus;
}

const PUBLIC_AUTH_PATHS = [
  '/login',
  '/signup',
  '/reset-password',
  '/auth/callback',
];

function isPublicAuthPath(pathname: string): boolean {
  return PUBLIC_AUTH_PATHS.some(
    (path) => pathname === path || pathname.startsWith(`${path}/`),
  );
}

const AuthContext = createContext<AuthContextValue | undefined>(undefined);

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [state, setState] = useState<AuthState>({
    user: null,
    session: null,
    status: 'loading',
  });

  useEffect(() => {
    const client = getSupabaseBrowserClient();
    let mounted = true;
    let activeUserId: string | null = null;

    setAuthFailureHandler((returnTo) => {
      queryClient.clear();
      window.location.assign(loginUrlFor(returnTo));
    });

    const applySession = (session: Session | null) => {
      if (!mounted) {
        return;
      }

      const nextUserId = session?.user.id ?? null;

      if (activeUserId !== null && activeUserId !== nextUserId) {
        queryClient.clear();
      }

      activeUserId = nextUserId;

      if (session) {
        setState({
          user: session.user,
          session,
          status: 'authenticated',
        });
      } else {
        setState({ user: null, session: null, status: 'unauthenticated' });
      }
    };

    const {
      data: { subscription },
    } = client.auth.onAuthStateChange((event, session) => {
      if (!mounted) {
        return;
      }

      if (event === 'SIGNED_OUT') {
        applySession(null);
        queryClient.clear();

        if (
          typeof window !== 'undefined' &&
          !isPublicAuthPath(window.location.pathname)
        ) {
          void navigate({ to: '/login', replace: true });
        }

        return;
      }

      if (session) {
        resetAuthFailureGuard();
      }

      applySession(session ?? null);
    });

    client.auth
      .getSession()
      .then(({ data, error }) => {
        if (!mounted || error) {
          return;
        }

        setState((current) => {
          if (current.status !== 'loading') {
            return current;
          }

          if (data.session) {
            activeUserId = data.session.user.id;
            return {
              user: data.session.user,
              session: data.session,
              status: 'authenticated',
            };
          }

          return { user: null, session: null, status: 'unauthenticated' };
        });
      })
      .catch(() => {
        // The auth state listener will settle the status.
      });

    return () => {
      mounted = false;
      subscription.unsubscribe();
      setAuthFailureHandler(undefined);
    };
  }, [navigate, queryClient]);

  const signOut = useCallback(async () => {
    const client = getSupabaseBrowserClient();

    await performSignOut({
      client,
      queryClient,
      navigate: (to) => navigate({ href: to }),
    });
  }, [navigate, queryClient]);

  const value = useMemo<AuthContextValue>(
    () => ({
      user: state.user,
      session: state.session,
      status: state.status,
      signOut,
    }),
    [state, signOut],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);

  if (!context) {
    throw new Error('useAuth must be used within an AuthProvider');
  }

  return context;
}
