import { Button } from '@/components/ui';
import type { AuthUser } from '@/types/auth';
import type { WorkspaceSectionId } from '@/types/navigation';
import { getUserInitials } from '@/utils/user';
import './Header.css';

export interface HeaderProps {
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

export function Header({
  activeSection,
  isSidebarOpen,
  onToggleSidebar,
  onSelectSection,
  user,
  isLoggingOut,
  onLogout,
}: HeaderProps) {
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
          aria-controls="polvex-mobile-drawer"
          onClick={onToggleSidebar}
        >
          <span aria-hidden="true">{isSidebarOpen ? '✕' : '☰'}</span>
        </button>

        <button
          type="button"
          className="polvex-header__brand-btn"
          onClick={() => {
            onSelectSection('overview');
          }}
        >
          <img
            src="/assets/branding/polvex-icon.png"
            alt=""
            className="polvex-header__logo"
            aria-hidden="true"
          />
          <span className="polvex-header__brand-text">
            <span className="polvex-header__title">POLVEX</span>
            <span className="polvex-header__tagline">
              Live Audience Polling
            </span>
          </span>
        </button>

        <nav className="polvex-header__nav" aria-label="Primary navigation">
          {TOP_NAV_LINKS.map((item) => {
            const isActive =
              activeSection === item.id ||
              (item.id === 'polls' &&
                (activeSection === 'poll-details' ||
                  activeSection === 'poll-results'));
            return (
              <button
                key={item.id}
                type="button"
                className={`polvex-header__nav-btn ${
                  isActive ? 'polvex-header__nav-btn--active' : ''
                }`}
                aria-current={isActive ? 'page' : undefined}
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
        {user && (
          <>
            <div className="polvex-header__user-chip">
              <span className="polvex-header__avatar" aria-hidden="true">
                {getUserInitials(user.fullName)}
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
