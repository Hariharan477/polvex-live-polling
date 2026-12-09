import { getAppEnvironment } from '@/utils/env';

const CSRF_COOKIE_NAME = 'polvex_csrf_token';
const CSRF_HEADER_NAME = 'X-CSRF-Token';

let inMemoryCsrfToken: string | null = null;
let inflightCsrfPromise: Promise<string | null> | null = null;

const PRE_AUTH_PATHS = new Set([
  '/auth/login',
  '/auth/register',
  '/auth/google',
]);

export class ApiError extends Error {
  readonly status: number;
  readonly code: string | undefined;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

export interface RequestOptions {
  readonly signal?: AbortSignal;
  readonly timeoutMs?: number;
}

interface BackendErrorPayload {
  readonly error?: unknown;
  readonly message?: unknown;
}

interface CsrfTokenResponse {
  readonly csrfToken?: unknown;
}

const DEFAULT_TIMEOUT_MS = 8000;

function readCookie(name: string): string | null {
  if (typeof document === 'undefined' || !document.cookie) {
    return null;
  }

  const targetPrefix = `${name}=`;
  const parts = document.cookie.split(';');
  for (const rawPart of parts) {
    const part = rawPart.trim();
    if (part.startsWith(targetPrefix)) {
      return decodeURIComponent(part.slice(targetPrefix.length));
    }
  }
  return null;
}

export function clearCachedCsrfToken(): void {
  inMemoryCsrfToken = null;
}

export async function refreshCsrfToken(
  signal?: AbortSignal,
): Promise<string | null> {
  if (inflightCsrfPromise) {
    return inflightCsrfPromise;
  }

  const { apiBaseUrl } = getAppEnvironment();
  const promise = (async () => {
    try {
      const response = await fetch(`${apiBaseUrl}/auth/csrf`, {
        method: 'GET',
        headers: { Accept: 'application/json' },
        credentials: 'include',
        ...(signal ? { signal } : {}),
      });

      const headerToken = response.headers.get(CSRF_HEADER_NAME)?.trim();
      if (headerToken) {
        inMemoryCsrfToken = headerToken;
      }

      if (response.ok) {
        try {
          const body = (await response.json()) as CsrfTokenResponse;
          if (typeof body.csrfToken === 'string' && body.csrfToken.trim()) {
            inMemoryCsrfToken = body.csrfToken.trim();
          }
        } catch {
          // Ignore non-JSON body; header or cookie already captures token.
        }
      }

      return readCookie(CSRF_COOKIE_NAME) ?? inMemoryCsrfToken;
    } catch {
      return null;
    } finally {
      inflightCsrfPromise = null;
    }
  })();

  inflightCsrfPromise = promise;
  return promise;
}

async function resolveCsrfToken(signal?: AbortSignal): Promise<string | null> {
  const existing = readCookie(CSRF_COOKIE_NAME) ?? inMemoryCsrfToken;
  if (existing) {
    return existing;
  }
  return refreshCsrfToken(signal);
}

async function parseErrorResponse(response: Response): Promise<ApiError> {
  try {
    const data = (await response.json()) as BackendErrorPayload;
    const message =
      typeof data.message === 'string' && data.message.trim().length > 0
        ? data.message
        : `Request failed with status ${String(response.status)}`;
    const code = typeof data.error === 'string' ? data.error : undefined;
    return new ApiError(message, response.status, code);
  } catch {
    return new ApiError(
      `Request failed with status ${String(response.status)}`,
      response.status,
    );
  }
}

async function executeRequest<T>(
  method: 'GET' | 'POST' | 'PATCH' | 'DELETE',
  path: string,
  body?: unknown,
  options: RequestOptions = {},
  allowPreAuthCsrfRetry = true,
): Promise<T> {
  const { apiBaseUrl } = getAppEnvironment();
  const normalizedPath = path.startsWith('/') ? path : `/${path}`;
  const controller = new AbortController();
  const timeoutMs = options.timeoutMs ?? DEFAULT_TIMEOUT_MS;

  const externalSignal = options.signal;
  const onExternalAbort = () => {
    controller.abort();
  };

  if (externalSignal) {
    if (externalSignal.aborted) {
      controller.abort();
    } else {
      externalSignal.addEventListener('abort', onExternalAbort, { once: true });
    }
  }

  const timeoutId = window.setTimeout(() => {
    controller.abort();
  }, timeoutMs);

  const headers: Record<string, string> = {
    Accept: 'application/json',
  };

  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }

  if (method !== 'GET') {
    const csrfToken = await resolveCsrfToken(controller.signal);
    if (csrfToken) {
      headers[CSRF_HEADER_NAME] = csrfToken;
    }
  }

  try {
    const init: RequestInit = {
      method,
      headers,
      credentials: 'include',
      signal: controller.signal,
    };

    if (body !== undefined) {
      init.body = JSON.stringify(body);
    }

    const response = await fetch(`${apiBaseUrl}${normalizedPath}`, init);

    const headerCsrf = response.headers.get(CSRF_HEADER_NAME)?.trim();
    if (headerCsrf) {
      inMemoryCsrfToken = headerCsrf;
    }

    if (!response.ok) {
      const apiError = await parseErrorResponse(response);
      if (
        allowPreAuthCsrfRetry &&
        method === 'POST' &&
        PRE_AUTH_PATHS.has(normalizedPath) &&
        apiError.status === 403 &&
        apiError.code === 'csrf_invalid'
      ) {
        clearCachedCsrfToken();
        const refreshed = await refreshCsrfToken(controller.signal);
        if (refreshed) {
          return await executeRequest<T>(method, path, body, options, false);
        }
      }
      throw apiError;
    }

    const payload = (await response.json()) as T;
    return payload;
  } finally {
    window.clearTimeout(timeoutId);
    if (externalSignal) {
      externalSignal.removeEventListener('abort', onExternalAbort);
    }
  }
}

export async function apiGet<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  return executeRequest<T>('GET', path, undefined, options);
}

export async function apiPost<T>(
  path: string,
  body?: unknown,
  options: RequestOptions = {},
): Promise<T> {
  return executeRequest<T>('POST', path, body, options);
}

export async function apiPatch<T>(
  path: string,
  body?: unknown,
  options: RequestOptions = {},
): Promise<T> {
  return executeRequest<T>('PATCH', path, body, options);
}

export async function apiDelete<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  return executeRequest<T>('DELETE', path, undefined, options);
}
