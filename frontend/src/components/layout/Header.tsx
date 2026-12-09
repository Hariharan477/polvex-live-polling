import { Badge, Button } from '@/components/ui';
import type { AuthUser } from '@/types/auth';
import type { ServiceState } from '@/types/health';
import type { WorkspaceSectionId } from '@/types/navigation';
import { getAppEnvironment } from '@/utils/env';
import './Header.css';

export interface HeaderProps {
  readonly backendState: ServiceState;
  readonly activeSection: WorkspaceSectionId;
  readonly isSidebarOpen: boolean;
  readonly onToggleSidebar: () => void;
  readonly onSelectSection: (section: WorkspaceSectionId) => void;
  readonly user: AuthUser | null;
  readonly isLoggingOut: boolean;
  readonly onLogout: () => void;
}

const TOP_NAV_LINKS: readonly {
  readonly id: WorkspaceSectionId;
  readonly label: string;
}[] = [
  { id: 'overview', label: 'Dashboard' },
  { id: 'polls', label: 'My Polls' },
  { id: 'create-poll', label: 'Create Poll' },
];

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

function getInitials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/);
  if (parts.length === 0 || !parts[0]) {
    return 'PX';
  }
  const first = parts[0].charAt(0).toUpperCase();
  const second =
    parts.length > 1 && parts[1] ? parts[1].charAt(0).toUpperCase() : '';
  return `${first}${second}`;
}

export function Header({
  backendState,
  activeSection,
  isSidebarOpen,
  onToggleSidebar,
  onSelectSection,
  user,
  isLoggingOut,
  onLogout,
}: HeaderProps) {
  const { diagnosticsEnabled } = getAppEnvironment();
  const statusBadge = getStatusBadgeProps(backendState);

  return (
    <header className="polvex-header">
      <div className="polvex-header__left">
        <button
          type="button"
          className="polvex-header__menu-btn"
          aria-label={
            isSidebarOpen ? 'Close navigation menu' : 'Open navigation menu'
          }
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
            <span className="polvex-header__tagline">
              Live Audience Polling
            </span>
          </div>
        </div>

        <nav className="polvex-header__nav" aria-label="Primary navigation">
          {TOP_NAV_LINKS.map((item) => {
            const isActive =
              activeSection === item.id ||
              (item.id === 'polls' && activeSection === 'poll-details');
            return (
              <button
                key={item.id}
                type="button"
                className={`polvex-header__nav-btn ${
                  isActive ? 'polvex-header__nav-btn--active' : ''
                }`}
                onClick={() => {
                  onSelectSection(item.id);
                }}
              >
                {item.label}
              </button>
            );
          })}
        </nav>
      </div>

      <div className="polvex-header__right">
        {diagnosticsEnabled && (
          <Badge tone={statusBadge.tone} showDot>
            {statusBadge.label}
          </Badge>
        )}

        {user && (
          <>
            <div className="polvex-header__user-chip">
              <span className="polvex-header__avatar" aria-hidden="true">
                {getInitials(user.fullName)}
              </span>
              <div className="polvex-header__user">
                <span className="polvex-header__user-name">
                  {user.fullName}
                </span>
                <span className="polvex-header__user-email">{user.email}</span>
              </div>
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
