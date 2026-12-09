import { useCallback, useEffect, useState } from 'react';
import { Badge, Button, Card } from '@/components/ui';
import { SystemStatusCard } from '@/features/workspace';
import type { UseBackendHealthReturn } from '@/hooks/useBackendHealth';
import { ApiError } from '@/services/apiClient';
import { getPollSummary } from '@/services/pollService';
import type { AuthUser } from '@/types/auth';
import type { WorkspaceSectionId } from '@/types/navigation';
import type { PollSummary, RecentPollSummary } from '@/types/poll';
import { getAppEnvironment } from '@/utils/env';
import {
  buildPollShareUrl,
  copyTextToClipboard,
  formatDateTime,
} from '@/utils/shareLink';
import './DashboardShellPage.css';
import './PollsPages.css';

export interface DashboardShellPageProps {
  readonly activeSection: WorkspaceSectionId;
  readonly health: UseBackendHealthReturn;
  readonly user: AuthUser | null;
  readonly onNavigate: (section: WorkspaceSectionId) => void;
  readonly onSelectPoll: (pollId: string) => void;
  readonly onOpenPublicShare: (shareId: string) => void;
}

export function DashboardShellPage({
  activeSection,
  health,
  user,
  onNavigate,
  onSelectPoll,
  onOpenPublicShare,
}: DashboardShellPageProps) {
  const { diagnosticsEnabled } = getAppEnvironment();
  const isDiagnostics = diagnosticsEnabled && activeSection === 'diagnostics';

  const [summary, setSummary] = useState<PollSummary | null>(null);
  const [isLoading, setIsLoading] = useState(!isDiagnostics);
  const [error, setError] = useState<string | null>(null);
  const [copiedPollId, setCopiedPollId] = useState<string | null>(null);

  const loadSummary = useCallback(async (signal?: AbortSignal) => {
    setIsLoading(true);
    setError(null);
    try {
      const next = await getPollSummary(signal);
      if (signal?.aborted) {
        return;
      }
      setSummary(next);
    } catch (err: unknown) {
      if (signal?.aborted) {
        return;
      }
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Unable to load dashboard metrics right now.');
      }
    } finally {
      if (!signal?.aborted) {
        setIsLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    if (isDiagnostics) {
      return;
    }
    const controller = new AbortController();
    void loadSummary(controller.signal);
    return () => {
      controller.abort();
    };
  }, [isDiagnostics, loadSummary]);

  async function handleCopyShareLink(poll: RecentPollSummary): Promise<void> {
    const ok = await copyTextToClipboard(buildPollShareUrl(poll.shareId));
    if (ok) {
      setCopiedPollId(poll.id);
      window.setTimeout(() => {
        setCopiedPollId((current) => (current === poll.id ? null : current));
      }, 2000);
    }
  }

  return (
    <div className="polvex-page">
      <section className="polvex-hero" aria-labelledby="polvex-hero-title">
        <div className="polvex-hero__eyebrow">
          <Badge tone="accent">POLVEX Workspace</Badge>
          {user && (
            <Badge tone="success" showDot>
              Signed in as {user.fullName}
            </Badge>
          )}
        </div>

        <h1 id="polvex-hero-title" className="polvex-hero__title">
          {isDiagnostics
            ? 'Service Diagnostics'
            : 'Your Polling Command Center'}
        </h1>

        <p className="polvex-hero__description">
          {isDiagnostics
            ? 'Administrative health verification for authorized operators.'
            : 'Create audience polls in seconds, share instant links anywhere, and track live responses in real time.'}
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
            View My Polls
          </Button>
          {diagnosticsEnabled && (
            <Button
              variant="ghost"
              onClick={() => {
                onNavigate(isDiagnostics ? 'overview' : 'diagnostics');
                if (!isDiagnostics) {
                  health.refresh();
                }
              }}
            >
              {isDiagnostics ? 'Back to Dashboard' : 'Service Diagnostics'}
            </Button>
          )}
        </div>
      </section>

      {isDiagnostics ? (
        <SystemStatusCard health={health} />
      ) : error ? (
        <Card title="Dashboard Unavailable">
          <div className="polvex-alert-error" role="alert">
            {error}
          </div>
          <div style={{ marginTop: 'var(--space-4)' }}>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                void loadSummary();
              }}
            >
              Retry
            </Button>
          </div>
        </Card>
      ) : isLoading || !summary ? (
        <>
          <div className="polvex-metrics-grid" aria-busy="true">
            {[1, 2, 3, 4].map((slot) => (
              <div key={slot} className="polvex-metric-card">
                <div
                  className="polvex-skeleton-line"
                  style={{ width: '55%' }}
                />
                <div
                  className="polvex-skeleton-line"
                  style={{ width: '35%', height: '1.75rem' }}
                />
              </div>
            ))}
          </div>
          <Card title="Loading recent polls...">
            <div className="polvex-loading-state" aria-busy="true">
              <div className="polvex-skeleton-line" style={{ width: '72%' }} />
              <div className="polvex-skeleton-line" style={{ width: '48%' }} />
            </div>
          </Card>
        </>
      ) : (
        <>
          <section aria-label="Poll statistics">
            <div className="polvex-metrics-grid">
              <div className="polvex-metric-card">
                <span className="polvex-metric-card__label">Total Polls</span>
                <span className="polvex-metric-card__value">
                  {String(summary.totalPolls)}
                </span>
                <span className="polvex-metric-card__hint">
                  Created in your workspace
                </span>
              </div>

              <div className="polvex-metric-card">
                <span className="polvex-metric-card__label">Active Polls</span>
                <span className="polvex-metric-card__value">
                  {String(summary.activePolls)}
                </span>
                <span className="polvex-metric-card__hint">
                  Accepting live votes
                </span>
              </div>

              <div className="polvex-metric-card">
                <span className="polvex-metric-card__label">Closed Polls</span>
                <span className="polvex-metric-card__value">
                  {String(summary.closedPolls)}
                </span>
                <span className="polvex-metric-card__hint">
                  Closed or expired
                </span>
              </div>

              <div className="polvex-metric-card">
                <span className="polvex-metric-card__label">Total Votes</span>
                <span className="polvex-metric-card__value">
                  {String(summary.totalVotes)}
                </span>
                <span className="polvex-metric-card__hint">
                  Recorded across your polls
                </span>
              </div>
            </div>
          </section>

          <section
            className="polvex-section"
            aria-labelledby="polvex-recent-polls-heading"
          >
            <div className="polvex-section__header">
              <div>
                <h2
                  id="polvex-recent-polls-heading"
                  className="polvex-section__title"
                >
                  Recent Polls
                </h2>
                <p className="polvex-section__subtitle">
                  Your latest polls and audience participation
                </p>
              </div>

              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  onNavigate('polls');
                }}
              >
                Manage All Polls
              </Button>
            </div>

            {summary.recentPolls.length === 0 ? (
              <Card>
                <div className="polvex-empty-state">
                  <Badge tone="accent">Get Started</Badge>
                  <h3 className="polvex-empty-state__title">
                    No polls created yet
                  </h3>
                  <p className="polvex-empty-state__copy">
                    Launch your first live poll in seconds and watch responses
                    update automatically for every participant.
                  </p>
                  <Button
                    variant="primary"
                    onClick={() => {
                      onNavigate('create-poll');
                    }}
                  >
                    + Create Your First Poll
                  </Button>
                </div>
              </Card>
            ) : (
              <div className="polvex-recent-list">
                {summary.recentPolls.map((item) => {
                  const statusLabel = item.isExpired
                    ? 'Expired'
                    : item.status === 'open'
                      ? 'Open'
                      : 'Closed';
                  const statusTone =
                    item.status === 'open' && !item.isExpired
                      ? 'success'
                      : item.isExpired
                        ? 'warning'
                        : 'neutral';

                  return (
                    <article key={item.id} className="polvex-recent-item">
                      <div className="polvex-recent-item__main">
                        <div className="polvex-recent-item__top">
                          <Badge tone={statusTone} showDot>
                            {statusLabel}
                          </Badge>
                          <Badge tone="accent">
                            {String(item.totalVotes)}{' '}
                            {item.totalVotes === 1 ? 'vote' : 'votes'}
                          </Badge>
                        </div>

                        <h3 className="polvex-recent-item__title">
                          {item.question}
                        </h3>

                        <div className="polvex-recent-item__meta">
                          <span>{String(item.optionCount)} options</span>
                          <span>Created {formatDateTime(item.createdAt)}</span>
                          {item.expiresAt && (
                            <span>
                              Expires {formatDateTime(item.expiresAt)}
                            </span>
                          )}
                        </div>
                      </div>

                      <div className="polvex-recent-item__actions">
                        <Button
                          size="sm"
                          variant="primary"
                          onClick={() => {
                            onSelectPoll(item.id);
                          }}
                        >
                          View Details
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          onClick={() => {
                            void handleCopyShareLink(item);
                          }}
                        >
                          {copiedPollId === item.id ? 'Copied!' : 'Copy Link'}
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => {
                            onOpenPublicShare(item.shareId);
                          }}
                        >
                          Public View
                        </Button>
                      </div>
                    </article>
                  );
                })}
              </div>
            )}
          </section>
        </>
      )}
    </div>
  );
}
