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

export type AppRoute =
  | { readonly name: 'login' }
  | { readonly name: 'signup' }
  | { readonly name: 'dashboard' }
  | { readonly name: 'polls' }
  | { readonly name: 'create-poll' }
  | { readonly name: 'poll-details'; readonly pollId: string }
  | { readonly name: 'poll-results'; readonly pollId: string }
  | { readonly name: 'public-share'; readonly shareId: string };
