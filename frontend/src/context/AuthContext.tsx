import {
  useCallback,
  useEffect,
  useMemo,
  useState,
} from 'react';
import type { ReactNode } from 'react';
import { AuthContext } from '@/context/authContextObject';
import type { AuthContextValue } from '@/context/authContextObject';
import { ApiError } from '@/services/apiClient';
import {
  bootstrapCsrfSession,
  fetchCurrentUser,
  loginUser,
  loginWithGoogle as loginWithGoogleService,
  logoutUser,
  registerUser,
} from '@/services/authService';
import type {
  AuthStatus,
  AuthUser,
  LoginPayload,
  RegisterPayload,
} from '@/types/auth';

export interface AuthProviderProps {
  readonly children: ReactNode;
}

export function AuthProvider({ children }: AuthProviderProps) {
  const [status, setStatus] = useState<AuthStatus>('loading');
  const [user, setUser] = useState<AuthUser | null>(null);

  const hydrateSession = useCallback(async (signal?: AbortSignal) => {
    try {
      const currentUser = await fetchCurrentUser(signal);
      if (signal?.aborted) {
        return;
      }
      setUser(currentUser);
      setStatus('authenticated');
    } catch (err: unknown) {
      if (signal?.aborted) {
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        setUser(null);
        setStatus('unauthenticated');
        void bootstrapCsrfSession(signal);
        return;
      }
      setUser(null);
      setStatus('unauthenticated');
      void bootstrapCsrfSession(signal);
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void hydrateSession(controller.signal);

    return () => {
      controller.abort();
    };
  }, [hydrateSession]);

  const login = useCallback(async (payload: LoginPayload): Promise<AuthUser> => {
    const loggedInUser = await loginUser(payload);
    setUser(loggedInUser);
    setStatus('authenticated');
    return loggedInUser;
  }, []);

  const loginWithGoogle = useCallback(
    async (idToken: string): Promise<AuthUser> => {
      const googleUser = await loginWithGoogleService(idToken);
      setUser(googleUser);
      setStatus('authenticated');
      return googleUser;
    },
    [],
  );

  const register = useCallback(
    async (payload: RegisterPayload): Promise<AuthUser> => {
      const registeredUser = await registerUser(payload);
      setUser(registeredUser);
      setStatus('authenticated');
      return registeredUser;
    },
    [],
  );

  const logout = useCallback(async (): Promise<void> => {
    try {
      await logoutUser();
    } finally {
      setUser(null);
      setStatus('unauthenticated');
      void bootstrapCsrfSession();
    }
  }, []);

  const refreshSession = useCallback(async (): Promise<void> => {
    await hydrateSession();
  }, [hydrateSession]);

  const value = useMemo<AuthContextValue>(
    () => ({
      status,
      user,
      isAuthenticated: status === 'authenticated' && user !== null,
      login,
      loginWithGoogle,
      register,
      logout,
      refreshSession,
    }),
    [status, user, login, loginWithGoogle, register, logout, refreshSession],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
