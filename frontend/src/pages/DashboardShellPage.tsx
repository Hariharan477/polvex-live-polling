import { Badge, Button, Card } from '@/components/ui';
import {
  ModuleRoadmapGrid,
  SystemStatusCard,
} from '@/features/workspace';
import type { UseBackendHealthReturn } from '@/hooks/useBackendHealth';
import type { AuthUser } from '@/types/auth';
import type { WorkspaceSectionId } from '@/types/navigation';
import './DashboardShellPage.css';

export interface DashboardShellPageProps {
  readonly activeSection: WorkspaceSectionId;
  readonly health: UseBackendHealthReturn;
  readonly user: AuthUser | null;
  readonly onNavigate: (section: WorkspaceSectionId) => void;
}

export function DashboardShellPage({
  activeSection,
  health,
  user,
  onNavigate,
}: DashboardShellPageProps) {
  const isDiagnostics = activeSection === 'diagnostics';

  return (
    <div className="polvex-page">
      <section className="polvex-hero" aria-labelledby="polvex-hero-title">
        <div className="polvex-hero__eyebrow">
          <Badge tone="accent">POLVEX Platform</Badge>
          <Badge tone="success" showDot>
            {user ? `Signed in as ${user.fullName}` : 'Authenticated Session'}
          </Badge>
        </div>

        <h1 id="polvex-hero-title" className="polvex-hero__title">
          {isDiagnostics
            ? 'System & API Diagnostics'
            : 'Real-Time Audience Polling Workspace'}
        </h1>

        <p className="polvex-hero__description">
          {isDiagnostics
            ? 'Live connectivity checks against the decoupled Go + Gin backend health endpoint without mock responses.'
            : 'Authenticated POLVEX workspace powered by React, strict TypeScript, Go + Gin, MongoDB, and Redis. Create polls and distribute shareable links.'}
        </p>

        <div className="polvex-hero__actions">
          <Button
            variant="primary"
            onClick={() => {
              onNavigate('create-poll');
            }}
          >
            + Create Poll
          </Button>
          <Button
            variant="secondary"
            onClick={() => {
              onNavigate('polls');
            }}
          >
            Open My Polls
          </Button>
          <Button
            variant="ghost"
            onClick={() => {
              onNavigate(isDiagnostics ? 'overview' : 'diagnostics');
              if (!isDiagnostics) {
                health.refresh();
              }
            }}
          >
            {isDiagnostics ? 'Back to Overview' : 'API Diagnostics'}
          </Button>
        </div>
      </section>

      <SystemStatusCard health={health} />

      {!isDiagnostics ? (
        <section aria-labelledby="polvex-modules-title">
          <div className="polvex-section-heading">
            <h2
              id="polvex-modules-title"
              className="polvex-section-heading__title"
            >
              Modular Architecture Scope
            </h2>
            <span className="polvex-section-heading__hint">
              Clean separation across authentication, polling, and diagnostics
            </span>
          </div>
          <ModuleRoadmapGrid />
        </section>
      ) : (
        <Card
          title="Environment & Boundary Guarantees"
          subtitle="Decoupled frontend and backend configuration"
        >
          <p>
            The frontend communicates solely with the Go + Gin REST API over
            HTTP/JSON with credentialed HttpOnly cookies and never accesses
            MongoDB or Redis directly.
          </p>
        </Card>
      )}
    </div>
  );
}
