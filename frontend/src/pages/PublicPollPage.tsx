import { useEffect, useState } from 'react';
import { Badge, Button, Card } from '@/components/ui';
import { useAuth } from '@/hooks/useAuth';
import { ApiError } from '@/services/apiClient';
import { getPublicPollByShareId } from '@/services/pollService';
import type { PublicPoll } from '@/types/poll';
import { formatDateTime } from '@/utils/shareLink';
import './PollsPages.css';

export interface PublicPollPageProps {
  readonly shareId: string;
  readonly onGoHome: () => void;
}

export function PublicPollPage({ shareId, onGoHome }: PublicPollPageProps) {
  const { isAuthenticated } = useAuth();
  const [poll, setPoll] = useState<PublicPoll | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    let active = true;

    async function loadPublicPoll(): Promise<void> {
      setIsLoading(true);
      setError(null);
      try {
        const res = await getPublicPollByShareId(shareId, controller.signal);
        if (!active) {
          return;
        }
        setPoll(res);
      } catch (err: unknown) {
        if (!active) {
          return;
        }
        if (err instanceof ApiError) {
          setError(err.message);
        } else {
          setError('Unable to load this shared poll.');
        }
      } finally {
        if (active) {
          setIsLoading(false);
        }
      }
    }

    void loadPublicPoll();
    return () => {
      active = false;
      controller.abort();
    };
  }, [shareId]);

  return (
    <div className="polvex-public-shell">
      <header className="polvex-public-header">
        <div className="polvex-header__brand">
          <span className="polvex-header__logo" aria-hidden="true">
            PX
          </span>
          <div className="polvex-header__brand-text">
            <span className="polvex-header__title">POLVEX</span>
            <span className="polvex-header__tagline">Shared Poll View</span>
          </div>
        </div>

        <Button size="sm" variant="secondary" onClick={onGoHome}>
          {isAuthenticated ? 'Back to Dashboard' : 'Sign in to POLVEX'}
        </Button>
      </header>

      <main className="polvex-public-main">
        <div className="polvex-public-card">
          {isLoading ? (
            <Card title="Loading Shared Poll">
              <p>Fetching poll details...</p>
            </Card>
          ) : error || !poll ? (
            <Card title="Poll Unavailable">
              <div className="polvex-alert-error" role="alert">
                {error ?? 'This shared poll link is invalid or unavailable.'}
              </div>
              <div style={{ marginTop: 'var(--space-4)' }}>
                <Button variant="secondary" onClick={onGoHome}>
                  {isAuthenticated ? 'Return to Dashboard' : 'Go to Sign In'}
                </Button>
              </div>
            </Card>
          ) : (
            <Card
              title={poll.question}
              subtitle={poll.description || undefined}
              headerAction={
                <Badge
                  tone={
                    poll.status === 'open' && !poll.isExpired
                      ? 'success'
                      : poll.isExpired
                        ? 'warning'
                        : 'neutral'
                  }
                  showDot
                >
                  {poll.isExpired
                    ? 'Expired'
                    : poll.status === 'open'
                      ? 'Open'
                      : 'Closed'}
                </Badge>
              }
            >
              <ul className="polvex-preview-options">
                {poll.options.map((opt, idx) => (
                  <li key={opt.id} className="polvex-preview-option">
                    <span className="polvex-preview-option__index">
                      {String.fromCharCode(65 + idx)}
                    </span>
                    <span>{opt.text}</span>
                  </li>
                ))}
              </ul>

              <div className="polvex-poll-card__meta">
                <span>Published {formatDateTime(poll.createdAt)}</span>
                {poll.expiresAt && (
                  <span>Expires {formatDateTime(poll.expiresAt)}</span>
                )}
              </div>

              <p className="polvex-public-notice">
                {poll.status === 'open' && !poll.isExpired
                  ? 'This poll is open for viewing. Real-time vote submission will be enabled in the live voting phase.'
                  : 'This poll is closed and no longer accepting responses.'}
              </p>
            </Card>
          )}
        </div>
      </main>
    </div>
  );
}
