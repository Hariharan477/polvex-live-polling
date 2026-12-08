import { Badge } from '@/components/ui';
import type { NavItem, WorkspaceSectionId } from '@/types/navigation';
import './Sidebar.css';

export interface SidebarProps {
  readonly items: readonly NavItem[];
  readonly activeSection: WorkspaceSectionId;
  readonly isOpen: boolean;
  readonly onSelectSection: (section: WorkspaceSectionId) => void;
  readonly onClose: () => void;
}

export function Sidebar({
  items,
  activeSection,
  isOpen,
  onSelectSection,
  onClose,
}: SidebarProps) {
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
        className={`polvex-sidebar ${isOpen ? 'polvex-sidebar--open' : ''}`}
        aria-label="Workspace navigation"
      >
        <div>
          <p className="polvex-sidebar__section-label">Workspace</p>
          <nav className="polvex-sidebar__nav">
            {items.map((item) => {
              const isActive = item.id === activeSection;
              return (
                <button
                  key={item.id}
                  type="button"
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
                  {item.badge && <Badge tone="neutral">{item.badge}</Badge>}
                </button>
              );
            })}
          </nav>
        </div>

        <div className="polvex-sidebar__footer">
          <p className="polvex-sidebar__footer-title">Phase 2 Foundation</p>
          <p className="polvex-sidebar__footer-copy">
            Core React + TypeScript + Vite shell connected to Go + Gin health
            diagnostics.
          </p>
        </div>
      </aside>
    </>
  );
}
