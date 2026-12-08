import { useCallback, useEffect, useState } from 'react';
import { Badge, Button, Card } from '@/components/ui';
import { useAuth } from '@/hooks/useAuth';
import { ApiError } from '@/services/apiClient';
import {
  getPollResultsByShareId,
  getPublicPollByShareId,
  submitVote,
} from '@/services/pollService';
import type { PollResults, PublicPoll } from '@/types/poll';
import { formatDateTime } from '@/utils/shareLink';
import './PollsPages.css';

export interface PublicPollPageProps {
  readonly shareId: string;
  readonly onGoHome: () => void;
}

export function PublicPollPage({ shareId, onGoHome }: PublicPollPageProps) {
  const { isAuthenticated } = useAuth();
  const [poll, setPoll] = useState<PublicPoll | null>(null);
  const [results, setResults] = useState<PollResults | null>(null);
  const [selectedOptionId, setSelectedOptionId] = useState<string>('');
  const [isLoading, setIsLoading] = useState(true);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [voteError, setVoteError] = useState<string | null>(null);
  const [duplicateNotice, setDuplicateNotice] = useState<string | null>(null);
  const [successNotice, setSuccessNotice] = useState<string | null>(null);

  const loadPollAndResults = useCallback(
    async (signal?: AbortSignal) => {
      setIsLoading(true);
      setError(null);
      try {
        // Load public poll first so the server issues voter & CSRF cookies cleanly.
        const publicPoll = await getPublicPollByShareId(shareId, signal);
        if (signal?.aborted) {
          return;
        }
        setPoll(publicPoll);

        const initialResults = await getPollResultsByShareId(shareId, signal);
        if (signal?.aborted) {
          return;
        }
        setResults(initialResults);
        if (initialResults.votedOptionId) {
          setSelectedOptionId(initialResults.votedOptionId);
        }
      } catch (err: unknown) {
        if (signal?.aborted) {
          return;
        }
        if (err instanceof ApiError) {
          setError(err.message);
        } else {
          setError('Unable to load this shared poll.');
        }
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [shareId],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadPollAndResults(controller.signal);
    return () => {
      controller.abort();
    };
  }, [loadPollAndResults]);

  async function handleRefreshResults(): Promise<void> {
    setIsRefreshing(true);
    setVoteError(null);
    try {
      const updated = await getPollResultsByShareId(shareId);
      setResults(updated);
      setPoll((prev) =>
        prev
          ? {
              ...prev,
              status: updated.status,
              isExpired: updated.isExpired,
            }
          : prev,
      );
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setVoteError(err.message);
      } else {
        setVoteError('Unable to refresh poll results.');
      }
    } finally {
      setIsRefreshing(false);
    }
  }

  async function handleSubmitVote(): Promise<void> {
    if (!selectedOptionId || isSubmitting) {
      return;
    }

    setIsSubmitting(true);
    setVoteError(null);
    setDuplicateNotice(null);
    setSuccessNotice(null);

    try {
      const response = await submitVote(shareId, selectedOptionId);
      setResults(response.results);
      setSuccessNotice(response.message);
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        if (err.code === 'duplicate_vote' || err.status === 409) {
          if (err.code === 'duplicate_vote') {
            setDuplicateNotice(err.message);
          } else {
            setVoteError(err.message);
          }
          // Refresh results from server so exact totals and voted state reflect reality.
          try {
            const latest = await getPollResultsByShareId(shareId);
            setResults(latest);
          } catch {
            // Preserve the primary duplicate/closed message above.
          }
        } else {
          setVoteError(err.message);
        }
      } else {
        setVoteError('Connection error while submitting your vote. Please retry.');
      }
    } finally {
      setIsSubmitting(false);
    }
  }

  const isClosed =
    Boolean(poll?.isExpired) ||
    poll?.status === 'closed' ||
    Boolean(results?.isExpired) ||
    results?.status === 'closed';
  const hasVoted = Boolean(results?.hasVoted);
  const canVote = Boolean(poll) && !isClosed && !hasVoted;

  return (
    <div className="polvex-public-shell">
      <header className="polvex-public-header">
        <div className="polvex-header__brand">
          <span className="polvex-header__logo" aria-hidden="true">
            PX
          </span>
          <div className="polvex-header__brand-text">
            <span className="polvex-header__title">POLVEX</span>
            <span className="polvex-header__tagline">Audience Poll</span>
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
              <p>Fetching poll options and current results...</p>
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
                    !isClosed
                      ? 'success'
                      : poll.isExpired || results?.isExpired
                        ? 'warning'
                        : 'neutral'
                  }
                  showDot
                >
                  {poll.isExpired || results?.isExpired
                    ? 'Expired'
                    : isClosed
                      ? 'Closed'
                      : 'Open'}
                </Badge>
              }
            >
              {successNotice && (
                <div className="polvex-alert-success" role="status">
                  {successNotice}
                </div>
              )}

              {duplicateNotice && (
                <div className="polvex-alert-warning" role="status">
                  {duplicateNotice}
                </div>
              )}

              {voteError && (
                <div
                  className="polvex-alert-error"
                  style={{ marginTop: 'var(--space-4)' }}
                  role="alert"
                >
                  {voteError}
                </div>
              )}

              {canVote ? (
                <>
                  <div
                    className="polvex-vote-options"
                    role="radiogroup"
                    aria-label={poll.question}
                  >
                    {poll.options.map((opt, idx) => {
                      const isSelected = selectedOptionId === opt.id;
                      const optionVotes = results?.options.find(
                        (item) => item.optionId === opt.id,
                      );

                      return (
                        <button
                          key={opt.id}
                          type="button"
                          role="radio"
                          aria-checked={isSelected}
                          disabled={isSubmitting}
                          className={`polvex-vote-option ${
                            isSelected ? 'polvex-vote-option--selected' : ''
                          }`}
                          onClick={() => {
                            setSelectedOptionId(opt.id);
                            setVoteError(null);
                          }}
                        >
                          <span className="polvex-vote-option__left">
                            <span
                              className="polvex-vote-option__radio"
                              aria-hidden="true"
                            />
                            <span className="polvex-preview-option__index">
                              {String.fromCharCode(65 + idx)}
                            </span>
                            <span>{opt.text}</span>
                          </span>

                          {optionVotes && (
                            <span className="polvex-result-item__stats">
                              {String(optionVotes.votes)}{' '}
                              {optionVotes.votes === 1 ? 'vote' : 'votes'}
                            </span>
                          )}
                        </button>
                      );
                    })}
                  </div>

                  <div className="polvex-vote-actions">
                    <Button
                      variant="primary"
                      size="lg"
                      disabled={!selectedOptionId || isSubmitting}
                      onClick={() => {
                        void handleSubmitVote();
                      }}
                    >
                      {isSubmitting ? 'Submitting Vote...' : 'Submit Vote'}
                    </Button>

                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={isRefreshing || isSubmitting}
                      onClick={() => {
                        void handleRefreshResults();
                      }}
                    >
                      {isRefreshing ? 'Refreshing...' : 'Refresh Results'}
                    </Button>
                  </div>
                </>
              ) : (
                <>
                  {results ? (
                    <ul className="polvex-results-list">
                      {results.options.map((opt, idx) => {
                        const isVotedChoice =
                          results.votedOptionId === opt.optionId;
                        return (
                          <li
                            key={opt.optionId}
                            className={`polvex-result-item ${
                              isVotedChoice ? 'polvex-result-item--voted' : ''
                            }`}
                          >
                            <div className="polvex-result-item__header">
                              <span className="polvex-result-item__label">
                                <span className="polvex-preview-option__index">
                                  {String.fromCharCode(65 + idx)}
                                </span>
                                <span>{opt.text}</span>
                                {isVotedChoice && (
                                  <Badge tone="accent">Your vote</Badge>
                                )}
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
                        );
                      })}
                    </ul>
                  ) : (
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
                  )}

                  <div className="polvex-vote-actions">
                    <span className="polvex-result-item__stats">
                      Total votes: {String(results?.totalVotes ?? 0)}
                    </span>

                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={isRefreshing}
                      onClick={() => {
                        void handleRefreshResults();
                      }}
                    >
                      {isRefreshing ? 'Refreshing...' : 'Refresh Results'}
                    </Button>
                  </div>
                </>
              )}

              <div className="polvex-poll-card__meta">
                <span>Published {formatDateTime(poll.createdAt)}</span>
                {poll.expiresAt && (
                  <span>Expires {formatDateTime(poll.expiresAt)}</span>
                )}
              </div>

              <p className="polvex-public-notice">
                {isClosed
                  ? 'This poll is closed and no longer accepting votes.'
                  : hasVoted
                    ? 'Your vote is recorded for this browser session. Refresh results anytime to check updated totals.'
                    : 'Select an option above and submit your vote without creating an account.'}
              </p>
            </Card>
          )}
        </div>
      </main>
    </div>
  );
}
