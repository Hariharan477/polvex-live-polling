import { useCallback, useEffect, useId, useState } from 'react';
import type { SubmitEvent } from 'react';
import { Badge, Button, Card, ConfirmDialog, FormField } from '@/components/ui';
import { ApiError } from '@/services/apiClient';
import {
  closePoll,
  deletePoll,
  getPollById,
  updatePoll,
} from '@/services/pollService';
import type { Poll } from '@/types/poll';
import {
  buildPollShareUrl,
  copyTextToClipboard,
  formatDateTime,
  toDateTimeLocalValue,
} from '@/utils/shareLink';
import './PollsPages.css';

export interface PollDetailsPageProps {
  readonly pollId: string;
  readonly onBack: () => void;
  readonly onViewResults: (pollId: string) => void;
  readonly onOpenPublicShare: (shareId: string) => void;
  readonly onDeleted: (message: string) => void;
}

interface OptionDraft {
  readonly key: number;
  readonly value: string;
}

export function PollDetailsPage({
  pollId,
  onBack,
  onViewResults,
  onOpenPublicShare,
  onDeleted,
}: PollDetailsPageProps) {
  const descriptionId = useId();
  const [poll, setPoll] = useState<Poll | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [isClosing, setIsClosing] = useState(false);
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);
  const [isDeleting, setIsDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  const [isEditing, setIsEditing] = useState(false);
  const [editQuestion, setEditQuestion] = useState('');
  const [editDescription, setEditDescription] = useState('');
  const [editOptions, setEditOptions] = useState<OptionDraft[]>([]);
  const [nextKey, setNextKey] = useState(1);
  const [editExpiresLocal, setEditExpiresLocal] = useState('');
  const [isSaving, setIsSaving] = useState(false);

  const hydrateEditFields = useCallback((source: Poll) => {
    setEditQuestion(source.question);
    setEditDescription(source.description);
    setEditOptions(
      source.options.map((opt, idx) => ({ key: idx + 1, value: opt.text })),
    );
    setNextKey(source.options.length + 1);
    setEditExpiresLocal(toDateTimeLocalValue(source.expiresAt));
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    let active = true;

    async function load(): Promise<void> {
      setIsLoading(true);
      setError(null);
      try {
        const loaded = await getPollById(pollId, controller.signal);
        if (!active) {
          return;
        }
        setPoll(loaded);
        hydrateEditFields(loaded);
      } catch (err: unknown) {
        if (!active) {
          return;
        }
        if (err instanceof ApiError) {
          setError(err.message);
        } else {
          setError('Unable to load poll details.');
        }
      } finally {
        if (active) {
          setIsLoading(false);
        }
      }
    }

    void load();
    return () => {
      active = false;
      controller.abort();
    };
  }, [pollId, hydrateEditFields]);

  async function handleCopy(): Promise<void> {
    if (!poll) {
      return;
    }
    const ok = await copyTextToClipboard(buildPollShareUrl(poll.shareId));
    if (ok) {
      setCopied(true);
      window.setTimeout(() => {
        setCopied(false);
      }, 2000);
    }
  }

  async function handleClosePoll(): Promise<void> {
    if (!poll) {
      return;
    }
    setIsClosing(true);
    setError(null);
    setSuccessMsg(null);
    try {
      const updated = await closePoll(poll.id);
      setPoll(updated);
      setIsEditing(false);
      setSuccessMsg('Poll has been closed.');
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Unable to close poll.');
      }
    } finally {
      setIsClosing(false);
    }
  }

  async function handleConfirmDelete(): Promise<void> {
    if (!poll || isDeleting) {
      return;
    }
    setIsDeleting(true);
    setDeleteError(null);
    setError(null);
    try {
      await deletePoll(poll.id);
      setShowDeleteConfirm(false);
      onDeleted(`Poll "${poll.question}" was deleted.`);
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setDeleteError(err.message);
      } else {
        setDeleteError('Unable to delete poll.');
      }
    } finally {
      setIsDeleting(false);
    }
  }

  async function handleSaveEdit(
    event: SubmitEvent<HTMLFormElement>,
  ): Promise<void> {
    event.preventDefault();
    if (!poll) {
      return;
    }
    setError(null);
    setSuccessMsg(null);

    const trimmedQ = editQuestion.trim();
    if (trimmedQ.length < 5 || trimmedQ.length > 280) {
      setError('Poll question must be between 5 and 280 characters.');
      return;
    }

    const cleanedOptions = editOptions.map((o) => o.value.trim());
    if (cleanedOptions.length < 2 || cleanedOptions.some((o) => o === '')) {
      setError('Provide at least 2 non-empty answer options.');
      return;
    }

    const seen = new Set<string>();
    for (const opt of cleanedOptions) {
      const key = opt.toLowerCase();
      if (seen.has(key)) {
        setError('Duplicate answer options are not allowed.');
        return;
      }
      seen.add(key);
    }

    let isoExpiration: string | undefined;
    if (editExpiresLocal.trim()) {
      const parsed = new Date(editExpiresLocal);
      if (Number.isNaN(parsed.getTime()) || parsed.getTime() <= Date.now()) {
        setError('Expiration date must be a valid future date and time.');
        return;
      }
      isoExpiration = parsed.toISOString();
    }

    setIsSaving(true);
    try {
      const updated = await updatePoll(poll.id, {
        question: trimmedQ,
        description: editDescription.trim(),
        options: cleanedOptions,
        ...(isoExpiration
          ? { expiresAt: isoExpiration }
          : { clearExpiresAt: Boolean(poll.expiresAt) }),
      });
      setPoll(updated);
      hydrateEditFields(updated);
      setIsEditing(false);
      setSuccessMsg('Poll updated successfully.');
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Unable to update poll.');
      }
    } finally {
      setIsSaving(false);
    }
  }

  if (isLoading) {
    return (
      <Card title="Loading poll details..." subtitle="Preparing poll configuration and share settings">
        <div className="polvex-loading-state" aria-busy="true">
          <div className="polvex-skeleton-line" style={{ width: '65%' }} />
          <div className="polvex-skeleton-line" style={{ width: '45%' }} />
          <div className="polvex-skeleton-line" style={{ width: '80%' }} />
        </div>
      </Card>
    );
  }

  if (!poll) {
    return (
      <div className="polvex-polls-page">
        <div className="polvex-alert-error" role="alert">
          {error ?? 'Poll not found.'}
        </div>
        <div>
          <Button variant="secondary" onClick={onBack}>
            Back to My Polls
          </Button>
        </div>
      </div>
    );
  }

  const isOpen = poll.status === 'open' && !poll.isExpired;
  const shareUrl = buildPollShareUrl(poll.shareId);

  return (
    <div className="polvex-polls-page">
      <div className="polvex-page-header">
        <div>
          <h1 className="polvex-page-header__title">Poll Details</h1>
          <p className="polvex-page-header__subtitle">
            Manage sharing, edit open questions, or close this poll.
          </p>
        </div>

        <div className="polvex-page-header__actions">
          <Button variant="ghost" onClick={onBack}>
            Back to My Polls
          </Button>
          <Button
            variant="primary"
            onClick={() => {
              onViewResults(poll.id);
            }}
          >
            View Live Results
          </Button>
          {isOpen && !isEditing && (
            <Button
              variant="secondary"
              onClick={() => {
                hydrateEditFields(poll);
                setIsEditing(true);
              }}
            >
              Edit Poll
            </Button>
          )}
          {isOpen && (
            <Button
              variant="secondary"
              disabled={isClosing}
              onClick={() => {
                void handleClosePoll();
              }}
            >
              {isClosing ? 'Closing...' : 'Close Poll'}
            </Button>
          )}
          {!isOpen && (
            <Button
              variant="danger"
              disabled={isClosing || isDeleting}
              onClick={() => {
                setDeleteError(null);
                setShowDeleteConfirm(true);
              }}
            >
              {isDeleting ? 'Deleting...' : 'Delete Poll'}
            </Button>
          )}
        </div>
      </div>

      {error && (
        <div className="polvex-alert-error" role="alert">
          {error}
        </div>
      )}

      {successMsg && (
        <div className="polvex-alert-success" role="status">
          {successMsg}
        </div>
      )}

      <Card
        title="Public Share Link"
        subtitle="Share this unguessable URL with participants"
      >
        <div className="polvex-share-box">
          <span className="polvex-share-box__url">{shareUrl}</span>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => {
              void handleCopy();
            }}
          >
            {copied ? 'Copied!' : 'Copy Share Link'}
          </Button>
          <Button
            size="sm"
            variant="primary"
            onClick={() => {
              onOpenPublicShare(poll.shareId);
            }}
          >
            Open Public View
          </Button>
        </div>
      </Card>

      {isEditing && isOpen ? (
        <Card
          title="Edit Poll"
          subtitle="Updates apply immediately to the public share view"
        >
          <form
            className="polvex-poll-form"
            noValidate
            onSubmit={(e) => {
              void handleSaveEdit(e);
            }}
          >
            <FormField
              label="Poll question"
              value={editQuestion}
              disabled={isSaving}
              onChange={(e) => {
                setEditQuestion(e.target.value);
              }}
            />

            <div className="polvex-field">
              <label htmlFor={descriptionId} className="polvex-field__label">
                Description (optional)
              </label>
              <textarea
                id={descriptionId}
                className="polvex-textarea"
                value={editDescription}
                disabled={isSaving}
                onChange={(e) => {
                  setEditDescription(e.target.value);
                }}
              />
            </div>

            <div>
              <div className="polvex-field__label-row">
                <span className="polvex-field__label">Answer options</span>
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={isSaving || editOptions.length >= 10}
                  onClick={() => {
                    setEditOptions((prev) => [
                      ...prev,
                      { key: nextKey, value: '' },
                    ]);
                    setNextKey((k) => k + 1);
                  }}
                >
                  + Add Option
                </Button>
              </div>

              <div
                className="polvex-options-list"
                style={{ marginTop: 'var(--space-3)' }}
              >
                {editOptions.map((opt, idx) => (
                  <div key={opt.key} className="polvex-option-row">
                    <FormField
                      label={`Option ${String(idx + 1)}`}
                      value={opt.value}
                      disabled={isSaving}
                      onChange={(e) => {
                        const val = e.target.value;
                        setEditOptions((prev) =>
                          prev.map((item) =>
                            item.key === opt.key
                              ? { ...item, value: val }
                              : item,
                          ),
                        );
                      }}
                    />
                    <div className="polvex-option-row__remove">
                      <Button
                        size="md"
                        variant="ghost"
                        disabled={isSaving || editOptions.length <= 2}
                        onClick={() => {
                          setEditOptions((prev) =>
                            prev.filter((item) => item.key !== opt.key),
                          );
                        }}
                      >
                        Remove
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <FormField
              label="Expiration time (optional)"
              type="datetime-local"
              value={editExpiresLocal}
              disabled={isSaving}
              onChange={(e) => {
                setEditExpiresLocal(e.target.value);
              }}
            />

            <div className="polvex-page-header__actions">
              <Button type="submit" variant="primary" disabled={isSaving}>
                {isSaving ? 'Saving Changes...' : 'Save Changes'}
              </Button>
              <Button
                type="button"
                variant="secondary"
                disabled={isSaving}
                onClick={() => {
                  setIsEditing(false);
                }}
              >
                Cancel
              </Button>
            </div>
          </form>
        </Card>
      ) : (
        <Card
          title={poll.question}
          subtitle={poll.description || 'No description provided'}
          headerAction={
            <Badge
              tone={
                isOpen ? 'success' : poll.isExpired ? 'warning' : 'neutral'
              }
              showDot
            >
              {poll.isExpired ? 'Expired' : isOpen ? 'Open' : 'Closed'}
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
            <span>Created: {formatDateTime(poll.createdAt)}</span>
            <span>Updated: {formatDateTime(poll.updatedAt)}</span>
            <span>Expires: {formatDateTime(poll.expiresAt)}</span>
          </div>
        </Card>
      )}

      <ConfirmDialog
        open={showDeleteConfirm}
        title="Delete poll?"
        description={`Are you sure you want to delete "${poll.question}"? Its public share link will stop accepting viewers while historical vote records remain preserved.`}
        confirmLabel="Delete Poll"
        busyLabel="Deleting..."
        confirmVariant="danger"
        isBusy={isDeleting}
        errorMessage={deleteError}
        onConfirm={() => {
          void handleConfirmDelete();
        }}
        onCancel={() => {
          if (!isDeleting) {
            setDeleteError(null);
            setShowDeleteConfirm(false);
          }
        }}
      />
    </div>
  );
}
