import { useState } from 'react';
import { AppShell } from '@/components/layout';
import { useBackendHealth } from '@/hooks/useBackendHealth';
import { DashboardShellPage } from '@/pages/DashboardShellPage';
import type { NavItem, WorkspaceSectionId } from '@/types/navigation';

const NAV_ITEMS: readonly NavItem[] = [
  {
    id: 'overview',
    label: 'Overview',
    description: 'Platform shell and architecture readiness',
  },
  {
    id: 'presenter',
    label: 'Presenter Studio',
    description: 'Poll authoring and session controls',
    badge: 'Shell',
  },
  {
    id: 'audience',
    label: 'Audience View',
    description: 'Participant voting flow',
    badge: 'Shell',
  },
  {
    id: 'diagnostics',
    label: 'API Diagnostics',
    description: 'Go + Gin health check status',
  },
];

export function App() {
  const [activeSection, setActiveSection] =
    useState<WorkspaceSectionId>('overview');
  const health = useBackendHealth();

  return (
    <AppShell
      navItems={NAV_ITEMS}
      activeSection={activeSection}
      backendState={health.state}
      onSelectSection={setActiveSection}
    >
      <DashboardShellPage
        activeSection={activeSection}
        health={health}
        onNavigate={setActiveSection}
      />
    </AppShell>
  );
}

export default App;
