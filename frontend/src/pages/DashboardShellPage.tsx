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

const SECTION_COPY: Record<
  WorkspaceSectionId,
  { readonly title: string; readonly summary: string }
> = {
  overview: {
    title: 'Real-Time Audience Polling Workspace',
    summary:
      'Authenticated POLVEX workspace powered by React, strict TypeScript, Go + Gin, and MongoDB JWT sessions. Ready for live poll creation and WebSocket streaming.',
  },
  presenter: {
    title: 'Presenter Studio Shell',
    summary:
      'Reserved workspace view for creating live polls, configuring question types, and managing session codes in upcoming feature phases.',
  },
  audience: {
    title: 'Audience Join Shell',
    summary:
      'Reserved participant viewport for entering a live session code and submitting real-time votes across desktop and mobile devices.',
  },
  diagnostics: {
    title: 'System & API Diagnostics',
    summary:
      'Live connectivity checks against the decoupled Go + Gin backend health endpoint without mock responses.',
  },
};

export function DashboardShellPage({
  activeSection,
  health,
  user,
  onNavigate,
}: DashboardShellPageProps) {
  const current = SECTION_COPY[activeSection];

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
          {current.title}
        </h1>

        <p className="polvex-hero__description">{current.summary}</p>

        <div className="polvex-hero__actions">
          <Button
            variant="primary"
            onClick={() => {
              onNavigate('diagnostics');
              health.refresh();
            }}
          >
            Verify Backend Connection
          </Button>
          <Button
            variant="secondary"
            onClick={() => {
              onNavigate(
                activeSection === 'overview' ? 'presenter' : 'overview',
              );
            }}
          >
            {activeSection === 'overview'
              ? 'Preview Presenter Shell'
              : 'Back to Overview'}
          </Button>
        </div>
      </section>

      <SystemStatusCard health={health} />

      {activeSection !== 'diagnostics' ? (
        <section aria-labelledby="polvex-modules-title">
          <div className="polvex-section-heading">
            <h2
              id="polvex-modules-title"
              className="polvex-section-heading__title"
            >
              Modular Architecture Scope
            </h2>
            <span className="polvex-section-heading__hint">
              Clean separation ready for feature implementation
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
