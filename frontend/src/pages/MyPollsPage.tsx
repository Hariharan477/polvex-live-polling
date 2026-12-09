import { useCallback, useEffect, useState } from 'react';
import { Badge, Button, Card } from '@/components/ui';
import { ApiError } from '@/services/apiClient';
import { closePoll, listMyPolls } from '@/services/pollService';
import type { Poll, PollListResponse } from '@/types/poll';
import {
  buildPollShareUrl,
  copyTextToClipboard,
  formatDateTime,
} from '@/utils/shareLink';
import './PollsPages.css';

export interface MyPollsPageProps {
  readonly onCreatePoll: () => void;
  readonly onSelectPoll: (pollId: string) => void;
  readonly onViewResults: (pollId: string) => void;
  readonly onOpenPublicShare: (shareId: string) => void;
}

const PAGE_LIMIT = 6;

export function MyPollsPage({
  onCreatePoll,
  onSelectPoll,
  onViewResults,
  onOpenPublicShare,
}: MyPollsPageProps) {
  const [page, setPage] = useState(1);
  const [data, setData] = useState<PollListResponse | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [copiedPollId, setCopiedPollId] = useState<string | null>(null);
  const [closingPollId, setClosingPollId] = useState<string | null>(null);

  const loadPolls = useCallback(
    async (targetPage: number, signal?: AbortSignal) => {
      setIsLoading(true);
      setError(null);
      try {
        const res = await listMyPolls(targetPage, PAGE_LIMIT, signal);
        if (signal?.aborted) {
          return;
        }
        setData(res);
      } catch (err: unknown) {
        if (signal?.aborted) {
          return;
        }
        if (err instanceof ApiError) {
          setError(err.message);
        } else {
          setError('Unable to load your polls right now.');
        }
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadPolls(page, controller.signal);
    return () => {
      controller.abort();
    };
  }, [page, loadPolls]);

  async function handleCopyShareLink(poll: Poll): Promise<void> {
    const ok = await copyTextToClipboard(buildPollShareUrl(poll.shareId));
    if (ok) {
      setCopiedPollId(poll.id);
      window.setTimeout(() => {
        setCopiedPollId((current) => (current === poll.id ? null : current));
      }, 2000);
    }
  }

  async function handleClosePoll(pollId: string): Promise<void> {
    setClosingPollId(pollId);
    setError(null);
    try {
      const updated = await closePoll(pollId);
      setData((prev) => {
        if (!prev) {
          return prev;
        }
        return {
          ...prev,
          polls: prev.polls.map((item) => (item.id === pollId ? updated : item)),
        };
      });
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Unable to close poll.');
      }
    } finally {
      setClosingPollId(null);
    }
  }

  return (
    <div className="polvex-polls-page">
      <div className="polvex-page-header">
        <div>
          <h1 className="polvex-page-header__title">My Polls</h1>
          <p className="polvex-page-header__subtitle">
            Create, review, share, and manage your audience polls.
          </p>
        </div>

        <div className="polvex-page-header__actions">
          <Button
            variant="secondary"
            disabled={isLoading}
            onClick={() => {
              void loadPolls(page);
            }}
          >
            Refresh
          </Button>
          <Button variant="primary" onClick={onCreatePoll}>
            + Create Poll
          </Button>
        </div>
      </div>

      {error && (
        <div className="polvex-alert-error" role="alert">
          {error}
        </div>
      )}

      {isLoading && !data ? (
        <Card title="Loading your polls..." subtitle="Fetching your latest workspace polls">
          <div className="polvex-loading-state" aria-busy="true">
            <div className="polvex-skeleton-line" style={{ width: '70%' }} />
            <div className="polvex-skeleton-line" style={{ width: '52%' }} />
            <div className="polvex-skeleton-line" style={{ width: '84%' }} />
          </div>
        </Card>
      ) : data && data.polls.length === 0 ? (
        <Card>
          <div className="polvex-empty-state">
            <Badge tone="accent">Empty Workspace</Badge>
            <h2 className="polvex-empty-state__title">No polls created yet</h2>
            <p className="polvex-empty-state__copy">
              Publish your first question with custom options and get an
              unguessable share link for your audience.
            </p>
            <Button variant="primary" onClick={onCreatePoll}>
              Create Your First Poll
            </Button>
          </div>
        </Card>
      ) : (
        data && (
          <>
            <div className="polvex-polls-grid">
              {data.polls.map((poll) => {
                const statusLabel = poll.isExpired
                  ? 'Expired'
                  : poll.status === 'open'
                    ? 'Open'
                    : 'Closed';
                const statusTone =
                  poll.status === 'open' && !poll.isExpired
                    ? 'success'
                    : poll.isExpired
                      ? 'warning'
                      : 'neutral';

                return (
                  <Card
                    key={poll.id}
                    title={poll.question}
                    subtitle={
                      poll.description
                        ? poll.description
                        : `${String(poll.options.length)} options`
                    }
                    headerAction={
                      <Badge tone={statusTone} showDot>
                        {statusLabel}
                      </Badge>
                    }
                    interactive
                  >
                    <div className="polvex-poll-card__meta">
                      <span>{String(poll.options.length)} options</span>
                      <span>Created {formatDateTime(poll.createdAt)}</span>
                      {poll.expiresAt && (
                        <span>Expires {formatDateTime(poll.expiresAt)}</span>
                      )}
                    </div>

                    <div className="polvex-poll-card__actions">
                      <Button
                        size="sm"
                        variant="primary"
                        onClick={() => {
                          onViewResults(poll.id);
                        }}
                      >
                        View Live Results
                      </Button>

                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          onSelectPoll(poll.id);
                        }}
                      >
                        View Details
                      </Button>

                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          void handleCopyShareLink(poll);
                        }}
                      >
                        {copiedPollId === poll.id
                          ? 'Copied!'
                          : 'Copy Share Link'}
                      </Button>

                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => {
                          onOpenPublicShare(poll.shareId);
                        }}
                      >
                        Public View
                      </Button>

                      {poll.status === 'open' && !poll.isExpired && (
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={closingPollId === poll.id}
                          onClick={() => {
                            void handleClosePoll(poll.id);
                          }}
                        >
                          {closingPollId === poll.id ? 'Closing...' : 'Close'}
                        </Button>
                      )}
                    </div>
                  </Card>
                );
              })}
            </div>

            {data.totalPages > 1 && (
              <div className="polvex-pagination">
                <span>
                  Page {String(data.page)} of {String(data.totalPages)} (
                  {String(data.total)} total polls)
                </span>
                <div className="polvex-pagination__buttons">
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={page <= 1 || isLoading}
                    onClick={() => {
                      setPage((p) => Math.max(1, p - 1));
                    }}
                  >
                    Previous
                  </Button>
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={page >= data.totalPages || isLoading}
                    onClick={() => {
                      setPage((p) => p + 1);
                    }}
                  >
                    Next
                  </Button>
                </div>
              </div>
            )}
          </>
        )
      )}
    </div>
  );
}
