const DEFAULT_API_BASE_URL = 'http://localhost:8080/api/v1';
const DEFAULT_WS_BASE_URL = 'ws://localhost:8080/ws';

function trimTrailingSlash(url: string): string {
  return url.endsWith('/') ? url.slice(0, -1) : url;
}

export interface AppEnvironment {
  readonly apiBaseUrl: string;
  readonly wsBaseUrl: string;
  readonly googleClientId: string | null;
}

export function getAppEnvironment(): AppEnvironment {
  const rawApiUrl = import.meta.env.VITE_API_BASE_URL?.trim();
  const rawWsUrl = import.meta.env.VITE_WS_BASE_URL?.trim();
  const rawGoogleClientId = import.meta.env.VITE_GOOGLE_CLIENT_ID?.trim();

  return {
    apiBaseUrl: trimTrailingSlash(
      rawApiUrl && rawApiUrl.length > 0 ? rawApiUrl : DEFAULT_API_BASE_URL,
    ),
    wsBaseUrl: trimTrailingSlash(
      rawWsUrl && rawWsUrl.length > 0 ? rawWsUrl : DEFAULT_WS_BASE_URL,
    ),
    googleClientId:
      rawGoogleClientId && rawGoogleClientId.length > 0
        ? rawGoogleClientId
        : null,
  };
}
