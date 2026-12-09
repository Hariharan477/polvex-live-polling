import { Badge, Button, Card } from '@/components/ui';
import type { UseBackendHealthReturn } from '@/hooks/useBackendHealth';
import { getAppEnvironment } from '@/utils/env';
import './SystemStatusCard.css';

export interface SystemStatusCardProps {
  readonly health: UseBackendHealthReturn;
}

export function SystemStatusCard({ health }: SystemStatusCardProps) {
  const env = getAppEnvironment();

  const statusTone =
    health.state === 'healthy'
      ? 'success'
      : health.state === 'degraded'
        ? 'warning'
        : 'error';

  const statusLabel = health.isLoading
    ? 'Checking...'
    : health.state === 'healthy'
      ? 'Connected'
      : health.state === 'degraded'
        ? 'Degraded'
        : 'Unreachable';

  return (
    <Card
      title="Service Diagnostics"
      subtitle={
        env.diagnosticsEnabled
          ? `Health endpoint: ${env.apiBaseUrl}/health`
          : 'Live service health check'
      }
      headerAction={
        <Button
          variant="secondary"
          size="sm"
          disabled={health.isLoading}
          onClick={health.refresh}
        >
          {health.isLoading ? 'Checking...' : 'Check Health'}
        </Button>
      }
    >
      <div className="polvex-status-grid">
        <div className="polvex-status-metric">
          <div className="polvex-status-metric__label">Status</div>
          <div className="polvex-status-metric__value">
            <Badge tone={statusTone} showDot>
              {statusLabel}
            </Badge>
          </div>
        </div>

        <div className="polvex-status-metric">
          <div className="polvex-status-metric__label">Service</div>
          <div className="polvex-status-metric__value">
            {health.data?.service ?? 'Not connected'}
          </div>
        </div>

        <div className="polvex-status-metric">
          <div className="polvex-status-metric__label">Environment</div>
          <div className="polvex-status-metric__value">
            {health.data?.environment ?? '—'}
          </div>
        </div>

        <div className="polvex-status-metric">
          <div className="polvex-status-metric__label">Last Checked</div>
          <div className="polvex-status-metric__value">
            {health.checkedAt ?? 'Pending'}
          </div>
        </div>
      </div>

      {health.error && (
        <p className="polvex-status-message polvex-status-message--error">
          {health.error}
          {env.diagnosticsEnabled
            ? ` — Check backend connectivity (${env.apiBaseUrl}).`
            : ' — Please try again shortly.'}
        </p>
      )}
    </Card>
  );
}
