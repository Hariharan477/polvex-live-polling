import { Badge, Button } from '@/components/ui';
import type { AuthUser } from '@/types/auth';
import type { ServiceState } from '@/types/health';
import './Header.css';

export interface HeaderProps {
  readonly backendState: ServiceState;
  readonly isSidebarOpen: boolean;
  readonly onToggleSidebar: () => void;
  readonly user: AuthUser | null;
  readonly isLoggingOut: boolean;
  readonly onLogout: () => void;
}

function getStatusBadgeProps(state: ServiceState): {
  tone: 'success' | 'warning' | 'error';
  label: string;
} {
  switch (state) {
    case 'healthy':
      return { tone: 'success', label: 'API Online' };
    case 'degraded':
      return { tone: 'warning', label: 'API Degraded' };
    case 'offline':
      return { tone: 'error', label: 'API Offline' };
  }
}

export function Header({
  backendState,
  isSidebarOpen,
  onToggleSidebar,
  user,
  isLoggingOut,
  onLogout,
}: HeaderProps) {
  const statusBadge = getStatusBadgeProps(backendState);

  return (
    <header className="polvex-header">
      <div className="polvex-header__left">
        <button
          type="button"
          className="polvex-header__menu-btn"
          aria-label={isSidebarOpen ? 'Close navigation menu' : 'Open navigation menu'}
          aria-expanded={isSidebarOpen}
          onClick={onToggleSidebar}
        >
          <span aria-hidden="true">{isSidebarOpen ? '✕' : '☰'}</span>
        </button>

        <div className="polvex-header__brand">
          <span className="polvex-header__logo" aria-hidden="true">
            PX
          </span>
          <div className="polvex-header__brand-text">
            <span className="polvex-header__title">POLVEX</span>
            <span className="polvex-header__tagline">Live Audience Polling</span>
          </div>
        </div>
      </div>

      <div className="polvex-header__right">
        <Badge tone={statusBadge.tone} showDot>
          {statusBadge.label}
        </Badge>

        {user && (
          <>
            <div className="polvex-header__user">
              <span className="polvex-header__user-name">{user.fullName}</span>
              <span className="polvex-header__user-email">{user.email}</span>
            </div>
            <Button
              variant="secondary"
              size="sm"
              disabled={isLoggingOut}
              onClick={onLogout}
            >
              {isLoggingOut ? 'Signing out...' : 'Sign out'}
            </Button>
          </>
        )}
      </div>
    </header>
  );
}
