import { useEffect } from 'react';
import { Button } from '@/components/ui';
import type { AuthUser } from '@/types/auth';
import type { NavItem, WorkspaceSectionId } from '@/types/navigation';
import { getUserInitials } from '@/utils/user';
import './Sidebar.css';

export interface SidebarProps {
  readonly items: readonly NavItem[];
  readonly activeSection: WorkspaceSectionId;
  readonly isOpen: boolean;
  readonly user: AuthUser | null;
  readonly isLoggingOut: boolean;
  readonly onLogout: () => void;
  readonly onSelectSection: (section: WorkspaceSectionId) => void;
  readonly onClose: () => void;
}

export function Sidebar({
  items,
  activeSection,
  isOpen,
  user,
  isLoggingOut,
  onLogout,
  onSelectSection,
  onClose,
}: SidebarProps) {
  useEffect(() => {
    if (!isOpen) {
      return;
    }

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onClose();
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [isOpen, onClose]);

  return (
    <>
      {isOpen && (
        <div
          className="polvex-sidebar-backdrop"
          aria-hidden="true"
          onClick={onClose}
        />
      )}

      <aside
        id="polvex-mobile-drawer"
        className={`polvex-sidebar ${isOpen ? 'polvex-sidebar--open' : ''}`}
        aria-label="Mobile navigation drawer"
        aria-hidden={!isOpen}
      >
        <div>
          <p className="polvex-sidebar__section-label">Navigation</p>
          <nav className="polvex-sidebar__nav">
            {items.map((item) => {
              const isActive =
                item.id === activeSection ||
                (item.id === 'polls' &&
                  (activeSection === 'poll-details' ||
                    activeSection === 'poll-results'));
              return (
                <button
                  key={item.id}
                  type="button"
                  tabIndex={isOpen ? 0 : -1}
                  className={`polvex-sidebar__item ${
                    isActive ? 'polvex-sidebar__item--active' : ''
                  }`}
                  aria-current={isActive ? 'page' : undefined}
                  onClick={() => {
                    onSelectSection(item.id);
                    onClose();
                  }}
                >
                  <span>{item.label}</span>
                </button>
              );
            })}
          </nav>
        </div>

        <div className="polvex-sidebar__account">
          {user && (
            <div className="polvex-sidebar__profile">
              <span className="polvex-header__avatar" aria-hidden="true">
                {getUserInitials(user.fullName)}
              </span>
              <div className="polvex-sidebar__profile-text">
                <span className="polvex-sidebar__profile-name">
                  {user.fullName}
                </span>
                <span className="polvex-sidebar__profile-email">
                  {user.email}
                </span>
              </div>
            </div>
          )}

          <Button
            variant="secondary"
            size="md"
            tabIndex={isOpen ? 0 : -1}
            className="polvex-sidebar__logout"
            disabled={isLoggingOut}
            onClick={() => {
              onClose();
              onLogout();
            }}
          >
            {isLoggingOut ? 'Signing out...' : 'Sign out'}
          </Button>
        </div>
      </aside>
    </>
  );
}
