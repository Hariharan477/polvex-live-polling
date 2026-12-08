import { createContext } from 'react';
import type {
  AuthStatus,
  AuthUser,
  LoginPayload,
  RegisterPayload,
} from '@/types/auth';

export interface AuthContextValue {
  readonly status: AuthStatus;
  readonly user: AuthUser | null;
  readonly isAuthenticated: boolean;
  readonly login: (payload: LoginPayload) => Promise<AuthUser>;
  readonly loginWithGoogle: (idToken: string) => Promise<AuthUser>;
  readonly register: (payload: RegisterPayload) => Promise<AuthUser>;
  readonly logout: () => Promise<void>;
  readonly refreshSession: () => Promise<void>;
}

export const AuthContext = createContext<AuthContextValue | null>(null);
