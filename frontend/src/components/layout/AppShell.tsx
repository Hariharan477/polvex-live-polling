import { useState } from 'react';
import type { ReactNode } from 'react';
import { Container } from '@/components/ui';
import type { AuthUser } from '@/types/auth';
import type { NavItem, WorkspaceSectionId } from '@/types/navigation';
import { Header } from './Header';
import { Sidebar } from './Sidebar';
import './AppShell.css';

export interface AppShellProps {
  readonly navItems: readonly NavItem[];
  readonly activeSection: WorkspaceSectionId;
  readonly user: AuthUser | null;
  readonly isLoggingOut: boolean;
  readonly onLogout: () => void;
  readonly onSelectSection: (section: WorkspaceSectionId) => void;
  readonly children: ReactNode;
}

export function AppShell({
  navItems,
  activeSection,
  user,
  isLoggingOut,
  onLogout,
  onSelectSection,
  children,
}: AppShellProps) {
  const [isSidebarOpen, setIsSidebarOpen] = useState(false);

  return (
    <div className="polvex-shell">
      <Header
        activeSection={activeSection}
        isSidebarOpen={isSidebarOpen}
        onToggleSidebar={() => {
          setIsSidebarOpen((prev) => !prev);
        }}
        onSelectSection={onSelectSection}
        user={user}
        isLoggingOut={isLoggingOut}
        onLogout={onLogout}
      />

      <div className="polvex-shell__body">
        <Sidebar
          items={navItems}
          activeSection={activeSection}
          isOpen={isSidebarOpen}
          user={user}
          isLoggingOut={isLoggingOut}
          onLogout={onLogout}
          onSelectSection={onSelectSection}
          onClose={() => {
            setIsSidebarOpen(false);
          }}
        />

        <main className="polvex-shell__main">
          <Container className="polvex-shell__content">{children}</Container>

          <Container>
            <footer className="polvex-shell__footer">
              <span>POLVEX</span>
              <span>Real-Time Audience Polling</span>
            </footer>
          </Container>
        </main>
      </div>
    </div>
  );
}
