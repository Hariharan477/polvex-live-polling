import { getAppEnvironment } from '@/utils/env';

const CSRF_COOKIE_NAME = 'polvex_csrf_token';
const CSRF_HEADER_NAME = 'X-CSRF-Token';

let inMemoryCsrfToken: string | null = null;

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
  method: 'GET' | 'POST' | 'PATCH',
  path: string,
  body?: unknown,
  options: RequestOptions = {},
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
    const csrfToken = readCookie(CSRF_COOKIE_NAME) ?? inMemoryCsrfToken;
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
      throw await parseErrorResponse(response);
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
