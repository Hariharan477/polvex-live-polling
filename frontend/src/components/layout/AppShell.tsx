import { useState } from 'react';
import type { ReactNode } from 'react';
import { Container } from '@/components/ui';
import type { ServiceState } from '@/types/health';
import type { NavItem, WorkspaceSectionId } from '@/types/navigation';
import { Header } from './Header';
import { Sidebar } from './Sidebar';
import './AppShell.css';

export interface AppShellProps {
  readonly navItems: readonly NavItem[];
  readonly activeSection: WorkspaceSectionId;
  readonly backendState: ServiceState;
  readonly onSelectSection: (section: WorkspaceSectionId) => void;
  readonly children: ReactNode;
}

export function AppShell({
  navItems,
  activeSection,
  backendState,
  onSelectSection,
  children,
}: AppShellProps) {
  const [isSidebarOpen, setIsSidebarOpen] = useState(false);

  return (
    <div className="polvex-shell">
      <Header
        backendState={backendState}
        isSidebarOpen={isSidebarOpen}
        onToggleSidebar={() => {
          setIsSidebarOpen((prev) => !prev);
        }}
      />

      <div className="polvex-shell__body">
        <Sidebar
          items={navItems}
          activeSection={activeSection}
          isOpen={isSidebarOpen}
          onSelectSection={onSelectSection}
          onClose={() => {
            setIsSidebarOpen(false);
          }}
        />

        <main className="polvex-shell__main">
          <Container className="polvex-shell__content">{children}</Container>

          <Container>
            <footer className="polvex-shell__footer">
              <span>POLVEX Real-Time Audience Polling Platform</span>
              <span>Frontend: React + TypeScript + Vite</span>
            </footer>
          </Container>
        </main>
      </div>
    </div>
  );
}
