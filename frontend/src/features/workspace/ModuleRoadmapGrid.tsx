import { Badge, Card } from '@/components/ui';
import './ModuleRoadmapGrid.css';

interface PlatformModule {
  readonly id: string;
  readonly title: string;
  readonly subtitle: string;
  readonly description: string;
  readonly layer: string;
  readonly phaseStatus: string;
}

const PLATFORM_MODULES: readonly PlatformModule[] = [
  {
    id: 'presenter-studio',
    title: 'Presenter Studio',
    subtitle: 'Poll creation & session lifecycle',
    description:
      'Dedicated presenter workspace for authoring live polls, managing room codes, and moderating active Q&A or voting rounds.',
    layer: 'features/presenter',
    phaseStatus: 'Planned — Phase 3',
  },
  {
    id: 'audience-voting',
    title: 'Audience Voting',
    subtitle: 'Low-friction participant flow',
    description:
      'Mobile-first voting interface where attendees join via session code and submit responses with zero login friction.',
    layer: 'features/audience',
    phaseStatus: 'Planned — Phase 3',
  },
  {
    id: 'realtime-engine',
    title: 'Real-Time Sync Engine',
    subtitle: 'WebSockets + Redis Pub/Sub',
    description:
      'Sub-second vote tally broadcasting across connected presenters and audience devices backed by Go concurrency and Redis.',
    layer: 'services/ws',
    phaseStatus: 'Planned — Phase 4',
  },
];

export function ModuleRoadmapGrid() {
  return (
    <div className="polvex-module-grid">
      {PLATFORM_MODULES.map((mod) => (
        <Card
          key={mod.id}
          title={mod.title}
          subtitle={mod.subtitle}
          headerAction={<Badge tone="neutral">{mod.phaseStatus}</Badge>}
          interactive
        >
          <p>{mod.description}</p>
          <div className="polvex-module-card__meta">
            <span>Module Target</span>
            <code>{mod.layer}</code>
          </div>
        </Card>
      ))}
    </div>
  );
}
