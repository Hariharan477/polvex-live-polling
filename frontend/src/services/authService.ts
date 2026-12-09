import {
  apiGet,
  apiPost,
  clearCachedCsrfToken,
  refreshCsrfToken,
} from '@/services/apiClient';
import type {
  AuthResponse,
  AuthUser,
  LoginPayload,
  MessageResponse,
  RegisterPayload,
} from '@/types/auth';

export async function bootstrapCsrfSession(
  signal?: AbortSignal,
): Promise<void> {
  await refreshCsrfToken(signal);
}

export async function registerUser(
  payload: RegisterPayload,
): Promise<AuthUser> {
  const response = await apiPost<AuthResponse>('/auth/register', payload);
  return response.user;
}

export async function loginUser(payload: LoginPayload): Promise<AuthUser> {
  const response = await apiPost<AuthResponse>('/auth/login', payload);
  return response.user;
}

export async function loginWithGoogle(idToken: string): Promise<AuthUser> {
  const response = await apiPost<AuthResponse>('/auth/google', { idToken });
  return response.user;
}

export async function logoutUser(): Promise<MessageResponse> {
  const response = await apiPost<MessageResponse>('/auth/logout');
  clearCachedCsrfToken();
  return response;
}

export async function fetchCurrentUser(
  signal?: AbortSignal,
): Promise<AuthUser> {
  const response = await apiGet<AuthResponse>(
    '/auth/me',
    signal ? { signal } : undefined,
  );
  return response.user;
}
