export interface AuthUser {
  readonly id: string;
  readonly fullName: string;
  readonly email: string;
  readonly authProvider: 'local' | 'google';
  readonly createdAt: string;
  readonly updatedAt: string;
}

export interface RegisterPayload {
  readonly fullName: string;
  readonly email: string;
  readonly password: string;
}

export interface LoginPayload {
  readonly email: string;
  readonly password: string;
}

export interface AuthResponse {
  readonly user: AuthUser;
}

export interface MessageResponse {
  readonly message: string;
}

export type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated';

export type AppRoute = '/login' | '/signup' | '/dashboard';
