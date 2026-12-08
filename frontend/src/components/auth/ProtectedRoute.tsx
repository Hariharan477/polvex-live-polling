import { useEffect } from 'react';
import type { ReactNode } from 'react';
import { useAuth } from '@/hooks/useAuth';

export interface ProtectedRouteProps {
  readonly onUnauthenticated: () => void;
  readonly children: ReactNode;
}

export function ProtectedRoute({
  onUnauthenticated,
  children,
}: ProtectedRouteProps) {
  const { status } = useAuth();

  useEffect(() => {
    if (status === 'unauthenticated') {
      onUnauthenticated();
    }
  }, [status, onUnauthenticated]);

  if (status === 'loading') {
    return (
      <div
        className="polvex-auth-loading"
        role="status"
        aria-live="polite"
      >
        <div className="polvex-auth-loading__card">
          <span className="polvex-auth-loading__spinner" aria-hidden="true" />
          <p>Verifying your POLVEX session...</p>
        </div>
      </div>
    );
  }

  if (status === 'unauthenticated') {
    return null;
  }

  return <>{children}</>;
}
