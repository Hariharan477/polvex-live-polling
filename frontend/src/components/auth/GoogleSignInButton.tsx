import { useEffect, useRef, useState } from 'react';
import { useAuth } from '@/hooks/useAuth';
import { ApiError } from '@/services/apiClient';
import type { GoogleCredentialResponse } from '@/types/google';
import { getAppEnvironment } from '@/utils/env';
import './GoogleSignInButton.css';

const GIS_SCRIPT_URL = 'https://accounts.google.com/gsi/client';

let gsiScriptPromise: Promise<void> | null = null;

function loadGoogleIdentityScript(): Promise<void> {
  if (typeof window === 'undefined') {
    return Promise.reject(new Error('Window is unavailable'));
  }
  if (window.google?.accounts?.id) {
    return Promise.resolve();
  }
  if (gsiScriptPromise) {
    return gsiScriptPromise;
  }

  gsiScriptPromise = new Promise<void>((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(
      `script[src="${GIS_SCRIPT_URL}"]`,
    );
    if (existing) {
      existing.addEventListener('load', () => {
        resolve();
      });
      existing.addEventListener('error', () => {
        gsiScriptPromise = null;
        reject(new Error('Failed to load Google Identity Services'));
      });
      return;
    }

    const script = document.createElement('script');
    script.src = GIS_SCRIPT_URL;
    script.async = true;
    script.defer = true;
    script.onload = () => {
      resolve();
    };
    script.onerror = () => {
      gsiScriptPromise = null;
      reject(new Error('Failed to load Google Identity Services'));
    };
    document.head.appendChild(script);
  });

  return gsiScriptPromise;
}

export interface GoogleSignInButtonProps {
  readonly disabled?: boolean;
  readonly onStart?: () => void;
  readonly onSuccess: () => void;
  readonly onError: (message: string) => void;
}

export function GoogleSignInButton({
  disabled = false,
  onStart,
  onSuccess,
  onError,
}: GoogleSignInButtonProps) {
  const { loginWithGoogle } = useAuth();
  const { googleClientId } = getAppEnvironment();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [isVerifying, setIsVerifying] = useState(false);
  const [isSdkReady, setIsSdkReady] = useState(false);
  const [sdkUnavailable, setSdkUnavailable] = useState(false);

  const onStartRef = useRef(onStart);
  const onSuccessRef = useRef(onSuccess);
  const onErrorRef = useRef(onError);
  const loginWithGoogleRef = useRef(loginWithGoogle);

  onStartRef.current = onStart;
  onSuccessRef.current = onSuccess;
  onErrorRef.current = onError;
  loginWithGoogleRef.current = loginWithGoogle;

  useEffect(() => {
    if (!googleClientId) {
      return;
    }

    let cancelled = false;
    const targetClientId = googleClientId;

    async function initGoogleButton(): Promise<void> {
      try {
        await loadGoogleIdentityScript();
        if (cancelled) {
          return;
        }

        const googleId = window.google?.accounts?.id;
        const container = containerRef.current;
        if (!googleId || !container) {
          setSdkUnavailable(true);
          return;
        }

        googleId.initialize({
          client_id: targetClientId,
          callback: (response: GoogleCredentialResponse) => {
            if (!response.credential) {
              onErrorRef.current('Google did not return a valid credential.');
              return;
            }

            onStartRef.current?.();
            setIsVerifying(true);
            void loginWithGoogleRef
              .current(response.credential)
              .then(() => {
                if (!cancelled) {
                  onSuccessRef.current();
                }
              })
              .catch((err: unknown) => {
                if (cancelled) {
                  return;
                }
                if (err instanceof ApiError) {
                  if (err.code === 'csrf_invalid') {
                    onErrorRef.current(
                      'Security verification expired. Please try again with cookies enabled.',
                    );
                  } else {
                    onErrorRef.current(err.message);
                  }
                } else {
                  onErrorRef.current(
                    'Google Sign-In failed. Please try again.',
                  );
                }
              })
              .finally(() => {
                if (!cancelled) {
                  setIsVerifying(false);
                }
              });
          },
        });

        container.innerHTML = '';
        googleId.renderButton(container, {
          type: 'standard',
          theme: 'outline',
          size: 'large',
          text: 'continue_with',
          shape: 'rectangular',
          logo_alignment: 'left',
          width: 340,
        });
        setIsSdkReady(true);
      } catch {
        if (!cancelled) {
          setSdkUnavailable(true);
        }
      }
    }

    void initGoogleButton();

    return () => {
      cancelled = true;
    };
  }, [googleClientId]);

  if (!googleClientId) {
    return (
      <div className="polvex-google-auth">
        <button
          type="button"
          className="polvex-google-auth__fallback"
          disabled
          aria-disabled="true"
        >
          <span>Continue with Google</span>
        </button>
        <p className="polvex-google-auth__note">
          Configure <code>VITE_GOOGLE_CLIENT_ID</code> to enable Google Sign-In.
        </p>
      </div>
    );
  }

  return (
    <div className="polvex-google-auth">
      <div
        ref={containerRef}
        className={`polvex-google-auth__slot ${
          disabled || isVerifying ? 'polvex-google-auth__slot--disabled' : ''
        }`}
        aria-busy={isVerifying}
      />

      {!isSdkReady && !sdkUnavailable && (
        <p className="polvex-google-auth__note">Loading Google Sign-In...</p>
      )}

      {isVerifying && (
        <p className="polvex-google-auth__note">Verifying Google account...</p>
      )}

      {sdkUnavailable && (
        <p className="polvex-google-auth__note">
          Google Sign-In script could not be loaded. Check network access or use
          email and password.
        </p>
      )}
    </div>
  );
}
