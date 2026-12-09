import { useCallback, useEffect, useState } from 'react';
import { Badge, Button, Card } from '@/components/ui';
import { usePollRealtime } from '@/hooks/usePollRealtime';
import { ApiError } from '@/services/apiClient';
import {
  getPollById,
  getPollResultsByShareId,
} from '@/services/pollService';
import type {
  Poll,
  PollRealtimeEvent,
  PollResults,
  RealtimeConnectionStatus,
} from '@/types/poll';
import {
  buildPollShareUrl,
  copyTextToClipboard,
  formatDateTime,
} from '@/utils/shareLink';
import './PollsPages.css';

export interface PollOwnerResultsPageProps {
  readonly pollId: string;
  readonly onBackToPolls: () => void;
  readonly onOpenDetails: (pollId: string) => void;
}

interface RealtimeBadgeMeta {
  readonly tone: 'success' | 'accent' | 'warning' | 'neutral';
  readonly label: string;
  readonly hint: string;
}

function getRealtimeBadgeMeta(
  status: RealtimeConnectionStatus,
  reconnectAttempt: number,
): RealtimeBadgeMeta {
  switch (status) {
    case 'live':
      return {
        tone: 'success',
        label: 'Live',
        hint: 'Automatic real-time updates active',
      };
    case 'connecting':
      return {
        tone: 'accent',
        label: 'Connecting',
        hint: 'Connecting to live results stream...',
      };
    case 'reconnecting':
      return {
        tone: 'warning',
        label: 'Reconnecting',
        hint: `Reconnecting (attempt ${String(Math.max(1, reconnectAttempt))})...`,
      };
    case 'fallback':
      return {
        tone: 'neutral',
        label: 'HTTP Fallback',
        hint: 'Live stream unavailable; refresh anytime',
      };
  }
}

function formatUpdatedTimestamp(isoString: string | null): string {
  if (!isoString) {
    return 'Waiting for sync';
  }
  const parsed = new Date(isoString);
  if (Number.isNaN(parsed.getTime())) {
    return isoString;
  }
  return parsed.toLocaleTimeString(undefined, {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

export function PollOwnerResultsPage({
  pollId,
  onBackToPolls,
  onOpenDetails,
}: PollOwnerResultsPageProps) {
  const [poll, setPoll] = useState<Poll | null>(null);
  const [results, setResults] = useState<PollResults | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [syncError, setSyncError] = useState<string | null>(null);
  const [copiedShareLink, setCopiedShareLink] = useState(false);
  const [lastUpdatedAt, setLastUpdatedAt] = useState<string | null>(null);

  const loadAuthorizedPollAndResults = useCallback(
    async (signal?: AbortSignal) => {
      setIsLoading(true);
      setError(null);
      setSyncError(null);

      try {
        // Verifies backend ownership before revealing private owner controls or results.
        const ownedPoll = await getPollById(pollId, signal);
        if (signal?.aborted) {
          return;
        }
        setPoll(ownedPoll);

        const initialResults = await getPollResultsByShareId(
          ownedPoll.shareId,
          signal,
        );
        if (signal?.aborted) {
          return;
        }
        setResults(initialResults);
        setLastUpdatedAt(new Date().toISOString());
      } catch (err: unknown) {
        if (signal?.aborted) {
          return;
        }
        if (err instanceof ApiError) {
          setError(err.message);
        } else {
          setError('Unable to load live poll results.');
        }
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [pollId],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadAuthorizedPollAndResults(controller.signal);
    return () => {
      controller.abort();
    };
  }, [loadAuthorizedPollAndResults]);

  const handleRealtimeEvent = useCallback((event: PollRealtimeEvent) => {
    setSyncError(null);
    setPoll((prev) =>
      prev
        ? {
            ...prev,
            question: event.question,
            status: event.status,
            isExpired: event.isExpired,
          }
        : prev,
    );

    setResults((prev) => {
      if (
        prev &&
        event.type === 'vote_update' &&
        event.totalVotes < prev.totalVotes &&
        event.status === prev.status &&
        event.isExpired === prev.isExpired
      ) {
        return prev;
      }

      return {
        shareId: event.shareId,
        question: event.question,
        status: event.status,
        isExpired: event.isExpired,
        totalVotes: event.totalVotes,
        options: event.options,
        hasVoted: false,
      };
    });

    setLastUpdatedAt(event.timestamp);
  }, []);

  const shareId = poll?.shareId ?? '';

  const handleFallbackSync = useCallback(async () => {
    if (!shareId) {
      return;
    }
    try {
      const latest = await getPollResultsByShareId(shareId);
      setResults(latest);
      setPoll((prev) =>
        prev
          ? {
              ...prev,
              question: latest.question,
              status: latest.status,
              isExpired: latest.isExpired,
            }
          : prev,
      );
      setLastUpdatedAt(new Date().toISOString());
      setSyncError(null);
    } catch {
      setSyncError('Unable to reach server for updated results.');
    }
  }, [shareId]);

  const realtime = usePollRealtime({
    shareId,
    enabled: Boolean(poll) && !isLoading && !error,
    onEvent: handleRealtimeEvent,
    onFallbackSync: handleFallbackSync,
  });

  async function handleManualRefresh(): Promise<void> {
    if (!poll || isRefreshing) {
      return;
    }
    setIsRefreshing(true);
    setSyncError(null);
    try {
      const latest = await getPollResultsByShareId(poll.shareId);
      setResults(latest);
      setPoll((prev) =>
        prev
          ? {
              ...prev,
              question: latest.question,
              status: latest.status,
              isExpired: latest.isExpired,
            }
          : prev,
      );
      setLastUpdatedAt(new Date().toISOString());
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setSyncError(err.message);
      } else {
        setSyncError('Unable to refresh poll results.');
      }
    } finally {
      setIsRefreshing(false);
    }
  }

  async function handleCopyShareLink(): Promise<void> {
    if (!poll) {
      return;
    }
    const ok = await copyTextToClipboard(buildPollShareUrl(poll.shareId));
    if (ok) {
      setCopiedShareLink(true);
      window.setTimeout(() => {
        setCopiedShareLink(false);
      }, 2000);
    }
  }

  if (isLoading) {
    return (
      <div className="polvex-polls-page">
        <Card
          title="Loading Live Results..."
          subtitle="Verifying poll ownership and loading authoritative tallies"
        >
          <div className="polvex-loading-state" aria-busy="true">
            <div className="polvex-skeleton-line" style={{ width: '70%' }} />
            <div className="polvex-skeleton-line" style={{ width: '48%' }} />
            <div className="polvex-skeleton-line" style={{ width: '85%' }} />
          </div>
        </Card>
      </div>
    );
  }

  if (error || !poll) {
    return (
      <div className="polvex-polls-page">
        <div className="polvex-alert-error" role="alert">
          {error ?? 'Poll results could not be loaded.'}
        </div>
        <div className="polvex-page-header__actions">
          <Button variant="secondary" onClick={onBackToPolls}>
            Back to My Polls
          </Button>
        </div>
      </div>
    );
  }

  const isExpired = Boolean(poll.isExpired || results?.isExpired);
  const isClosed = isExpired || poll.status === 'closed' || results?.status === 'closed';
  const statusLabel = isExpired ? 'Expired' : isClosed ? 'Closed' : 'Open';
  const statusTone = isClosed ? (isExpired ? 'warning' : 'neutral') : 'success';
  const liveBadge = getRealtimeBadgeMeta(
    realtime.status,
    realtime.reconnectAttempt,
  );
  const totalVotes = results?.totalVotes ?? 0;

  return (
    <div className="polvex-polls-page">
      <div className="polvex-page-header">
        <div className="polvex-owner-results__title-block">
          <div className="polvex-owner-results__badges">
            <Badge tone="accent">Owner Live Monitor</Badge>
            <Badge tone={statusTone} showDot>
              {statusLabel}
            </Badge>
          </div>
          <h1 className="polvex-page-header__title">{poll.question}</h1>
          {poll.description && (
            <p className="polvex-page-header__subtitle">{poll.description}</p>
          )}
        </div>

        <div className="polvex-page-header__actions">
          <Button
            variant="primary"
            onClick={() => {
              void handleCopyShareLink();
            }}
          >
            {copiedShareLink ? 'Link Copied!' : 'Share Poll'}
          </Button>
          <Button
            variant="secondary"
            onClick={() => {
              onOpenDetails(poll.id);
            }}
          >
            Poll Details
          </Button>
          <Button variant="ghost" onClick={onBackToPolls}>
            Back to My Polls
          </Button>
        </div>
      </div>

      <Card
        title="Live Response Breakdown"
        subtitle="Read-only presenter view — votes cast by your audience appear automatically"
        headerAction={
          <Badge tone="accent">
            {String(totalVotes)} {totalVotes === 1 ? 'total vote' : 'total votes'}
          </Badge>
        }
      >
        <div className="polvex-live-strip" aria-live="polite">
          <div className="polvex-live-strip__status">
            <Badge tone={liveBadge.tone} showDot>
              {liveBadge.label}
            </Badge>
            <span className="polvex-live-strip__hint">{liveBadge.hint}</span>
            {realtime.status === 'fallback' && (
              <Button
                size="sm"
                variant="ghost"
                onClick={realtime.reconnectNow}
              >
                Retry Live
              </Button>
            )}
          </div>

          <span className="polvex-result-item__stats">
            Last updated: {formatUpdatedTimestamp(lastUpdatedAt)}
          </span>
        </div>

        {syncError && (
          <div
            className="polvex-alert-error"
            style={{ marginBottom: 'var(--space-4)' }}
            role="alert"
          >
            {syncError}
          </div>
        )}

        {isClosed && (
          <div
            className="polvex-alert-warning"
            style={{ marginBottom: 'var(--space-4)', marginTop: 0 }}
            role="status"
          >
            {isExpired
              ? 'This poll has expired and is no longer accepting new votes.'
              : 'This poll is closed and no longer accepting new votes.'}
          </div>
        )}

        {results ? (
          <>
            <ul className="polvex-results-list">
              {results.options.map((opt, idx) => (
                <li key={opt.optionId} className="polvex-result-item">
                  <div className="polvex-result-item__header">
                    <span className="polvex-result-item__label">
                      <span className="polvex-preview-option__index">
                        {String.fromCharCode(65 + idx)}
                      </span>
                      <span>{opt.text}</span>
                    </span>

                    <span className="polvex-result-item__stats">
                      {String(opt.votes)}{' '}
                      {opt.votes === 1 ? 'vote' : 'votes'} (
                      {opt.percentage.toFixed(1)}%)
                    </span>
                  </div>

                  <div
                    className="polvex-result-bar"
                    role="progressbar"
                    aria-valuenow={Math.round(opt.percentage)}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-label={`${opt.text} vote share`}
                  >
                    <div
                      className="polvex-result-bar__fill"
                      style={{ width: `${String(opt.percentage)}%` }}
                    />
                  </div>
                </li>
              ))}
            </ul>

            {totalVotes === 0 && (
              <p className="polvex-public-notice">
                No votes have been submitted yet. Use &ldquo;Share Poll&rdquo;
                above to distribute the voting link to your audience.
              </p>
            )}
          </>
        ) : (
          <p className="polvex-public-notice">
            Results snapshot unavailable. Click &ldquo;Refresh Results&rdquo; to
            retry.
          </p>
        )}

        <div className="polvex-vote-actions">
          <div className="polvex-poll-card__meta" style={{ marginTop: 0 }}>
            <span>Created {formatDateTime(poll.createdAt)}</span>
            {poll.expiresAt && (
              <span>Expires {formatDateTime(poll.expiresAt)}</span>
            )}
          </div>

          <Button
            variant="secondary"
            size="sm"
            disabled={isRefreshing}
            onClick={() => {
              void handleManualRefresh();
            }}
          >
            {isRefreshing ? 'Refreshing...' : 'Refresh Results'}
          </Button>
        </div>
      </Card>
    </div>
  );
}
