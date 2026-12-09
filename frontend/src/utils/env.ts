const DEFAULT_API_BASE_URL = import.meta.env.DEV
  ? ['http://localhost', ':8080/api/v1'].join('')
  : '/api/v1';

function trimTrailingSlash(url: string): string {
  return url.endsWith('/') ? url.slice(0, -1) : url;
}

export interface AppEnvironment {
  readonly apiBaseUrl: string;
  readonly googleClientId: string | null;
  readonly diagnosticsEnabled: boolean;
}

export function getAppEnvironment(): AppEnvironment {
  const rawApiUrl = import.meta.env.VITE_API_BASE_URL?.trim();
  const rawGoogleClientId = import.meta.env.VITE_GOOGLE_CLIENT_ID?.trim();
  const rawDiagnosticsFlag = import.meta.env.VITE_ENABLE_DIAGNOSTICS?.trim();

  return {
    apiBaseUrl: trimTrailingSlash(
      rawApiUrl && rawApiUrl.length > 0 ? rawApiUrl : DEFAULT_API_BASE_URL,
    ),
    googleClientId:
      rawGoogleClientId && rawGoogleClientId.length > 0
        ? rawGoogleClientId
        : null,
    diagnosticsEnabled: import.meta.env.DEV || rawDiagnosticsFlag === 'true',
  };
}
