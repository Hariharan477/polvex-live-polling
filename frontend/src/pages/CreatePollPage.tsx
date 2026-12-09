import { useId, useState } from 'react';
import type { SubmitEvent } from 'react';
import { Badge, Button, Card, FormField } from '@/components/ui';
import { ApiError } from '@/services/apiClient';
import { createPoll } from '@/services/pollService';
import type { Poll } from '@/types/poll';
import {
  buildPollShareUrl,
  copyTextToClipboard,
  formatDateTime,
} from '@/utils/shareLink';
import './PollsPages.css';

export interface CreatePollPageProps {
  readonly onCancel: () => void;
  readonly onCreated: (poll: Poll) => void;
  readonly onViewDetails: (pollId: string) => void;
  readonly onViewResults: (pollId: string) => void;
  readonly onOpenPublicShare: (shareId: string) => void;
}

interface OptionDraft {
  readonly key: number;
  readonly value: string;
}

interface PollValidationErrors {
  readonly question?: string;
  readonly description?: string;
  readonly expiresAt?: string;
  readonly optionErrors: readonly (string | undefined)[];
  readonly general?: string;
}

const MIN_QUESTION_LEN = 5;
const MAX_QUESTION_LEN = 280;
const MAX_DESC_LEN = 1000;
const MIN_OPTIONS = 2;
const MAX_OPTIONS = 10;
const MAX_OPTION_LEN = 120;

function validatePollForm(
  question: string,
  description: string,
  options: readonly OptionDraft[],
  expiresAtLocal: string,
): PollValidationErrors {
  let questionErr: string | undefined;
  let descriptionErr: string | undefined;
  let expiresAtErr: string | undefined;
  let generalErr: string | undefined;

  const trimmedQ = question.trim();
  if (trimmedQ.length < MIN_QUESTION_LEN || trimmedQ.length > MAX_QUESTION_LEN) {
    questionErr = `Question must be between ${String(MIN_QUESTION_LEN)} and ${String(MAX_QUESTION_LEN)} characters`;
  }

  if (description.trim().length > MAX_DESC_LEN) {
    descriptionErr = `Description must not exceed ${String(MAX_DESC_LEN)} characters`;
  }

  if (options.length < MIN_OPTIONS || options.length > MAX_OPTIONS) {
    generalErr = `Provide between ${String(MIN_OPTIONS)} and ${String(MAX_OPTIONS)} options`;
  }

  const seen = new Set<string>();
  const optionErrors = options.map((opt) => {
    const trimmed = opt.value.trim();
    if (!trimmed) {
      return 'Option text cannot be empty';
    }
    if (trimmed.length > MAX_OPTION_LEN) {
      return `Option must not exceed ${String(MAX_OPTION_LEN)} characters`;
    }
    const normalized = trimmed.toLowerCase();
    if (seen.has(normalized)) {
      return 'Duplicate options are not allowed';
    }
    seen.add(normalized);
    return undefined;
  });

  if (expiresAtLocal.trim()) {
    const parsed = new Date(expiresAtLocal);
    if (Number.isNaN(parsed.getTime())) {
      expiresAtErr = 'Enter a valid expiration date and time';
    } else if (parsed.getTime() <= Date.now()) {
      expiresAtErr = 'Expiration date must be in the future';
    }
  }

  return {
    question: questionErr,
    description: descriptionErr,
    expiresAt: expiresAtErr,
    optionErrors,
    general: generalErr,
  };
}

export function CreatePollPage({
  onCancel,
  onCreated,
  onViewDetails,
  onViewResults,
  onOpenPublicShare,
}: CreatePollPageProps) {
  const descriptionId = useId();
  const [question, setQuestion] = useState('');
  const [description, setDescription] = useState('');
  const [options, setOptions] = useState<OptionDraft[]>([
    { key: 1, value: '' },
    { key: 2, value: '' },
  ]);
  const [nextKey, setNextKey] = useState(3);
  const [expiresAtLocal, setExpiresAtLocal] = useState('');
  const [validation, setValidation] = useState<PollValidationErrors>({
    optionErrors: [],
  });
  const [serverError, setServerError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [createdPoll, setCreatedPoll] = useState<Poll | null>(null);
  const [copied, setCopied] = useState(false);

  const hasValidationErrors = Boolean(
    validation.question ||
      validation.description ||
      validation.expiresAt ||
      validation.general ||
      validation.optionErrors.some(Boolean),
  );

  function addOption(): void {
    if (options.length >= MAX_OPTIONS) {
      return;
    }
    setOptions((prev) => [...prev, { key: nextKey, value: '' }]);
    setNextKey((k) => k + 1);
  }

  function removeOption(targetKey: number): void {
    if (options.length <= MIN_OPTIONS) {
      return;
    }
    setOptions((prev) => prev.filter((item) => item.key !== targetKey));
    setValidation((prev) => ({ ...prev, optionErrors: [] }));
  }

  function updateOptionValue(targetKey: number, value: string): void {
    setOptions((prev) =>
      prev.map((item) => (item.key === targetKey ? { ...item, value } : item)),
    );
  }

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    if (isSubmitting) {
      return;
    }

    setServerError(null);

    const nextValidation = validatePollForm(
      question,
      description,
      options,
      expiresAtLocal,
    );
    setValidation(nextValidation);

    const hasErr = Boolean(
      nextValidation.question ||
        nextValidation.description ||
        nextValidation.expiresAt ||
        nextValidation.general ||
        nextValidation.optionErrors.some(Boolean),
    );
    if (hasErr) {
      return;
    }

    setIsSubmitting(true);
    try {
      const isoExpiration = expiresAtLocal.trim()
        ? new Date(expiresAtLocal).toISOString()
        : undefined;

      const poll = await createPoll({
        question: question.trim(),
        description: description.trim(),
        options: options.map((o) => o.value.trim()),
        ...(isoExpiration ? { expiresAt: isoExpiration } : {}),
      });

      setQuestion('');
      setDescription('');
      setOptions([
        { key: nextKey, value: '' },
        { key: nextKey + 1, value: '' },
      ]);
      setNextKey((k) => k + 2);
      setExpiresAtLocal('');
      setValidation({ optionErrors: [] });
      setServerError(null);
      setCopied(false);
      setCreatedPoll(poll);
      onCreated(poll);
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setServerError(err.message);
      } else {
        setServerError('Unable to publish poll. Please try again.');
      }
    } finally {
      setIsSubmitting(false);
    }
  }

  const previewQuestion = question.trim() || 'Your poll question will appear here';
  const previewDescription = description.trim();
  const previewOptions = options.map((opt, idx) => ({
    key: opt.key,
    label: opt.value.trim() || `Option ${String(idx + 1)}`,
  }));

  return (
    <div className="polvex-polls-page">
      <div className="polvex-page-header">
        <div>
          <h1 className="polvex-page-header__title">Create New Poll</h1>
          <p className="polvex-page-header__subtitle">
            Author a poll, preview how participants will see it, and generate a
            shareable link.
          </p>
        </div>

        <div className="polvex-page-header__actions">
          <Button variant="ghost" onClick={onCancel}>
            Back to My Polls
          </Button>
        </div>
      </div>

      {createdPoll && (
        <div className="polvex-alert-success" role="status">
          <div>
            <strong>Poll published successfully.</strong> Share this link with
            your audience:
          </div>
          <div className="polvex-share-box">
            <span className="polvex-share-box__url">
              {buildPollShareUrl(createdPoll.shareId)}
            </span>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                void copyTextToClipboard(
                  buildPollShareUrl(createdPoll.shareId),
                ).then((ok) => {
                  if (ok) {
                    setCopied(true);
                    window.setTimeout(() => {
                      setCopied(false);
                    }, 2000);
                  }
                });
              }}
            >
              {copied ? 'Copied!' : 'Copy Share Link'}
            </Button>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                onOpenPublicShare(createdPoll.shareId);
              }}
            >
              View Poll
            </Button>
            <Button
              size="sm"
              variant="primary"
              onClick={() => {
                onViewResults(createdPoll.id);
              }}
            >
              View Live Results
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                onViewDetails(createdPoll.id);
              }}
            >
              Poll Details
            </Button>
          </div>
        </div>
      )}

      <div className="polvex-create-grid">
        <Card
          title="Poll Configuration"
          subtitle="Minimum 2 options required; duplicates are blocked"
        >
          <form
            className="polvex-poll-form"
            noValidate
            onSubmit={(e) => {
              void handleSubmit(e);
            }}
          >
            {(serverError || validation.general) && (
              <div className="polvex-alert-error" role="alert">
                {serverError ?? validation.general}
              </div>
            )}

            <FormField
              label="Poll question"
              name="question"
              placeholder="e.g., Which topic should we cover next?"
              hint={`${String(question.trim().length)}/${String(MAX_QUESTION_LEN)}`}
              value={question}
              error={validation.question}
              disabled={isSubmitting}
              onChange={(e) => {
                setQuestion(e.target.value);
                if (hasValidationErrors) {
                  setValidation((prev) => ({ ...prev, question: undefined }));
                }
              }}
            />

            <div className="polvex-field">
              <div className="polvex-field__label-row">
                <label htmlFor={descriptionId} className="polvex-field__label">
                  Description (optional)
                </label>
                <span className="polvex-field__hint">
                  {String(description.trim().length)}/{String(MAX_DESC_LEN)}
                </span>
              </div>
              <textarea
                id={descriptionId}
                className="polvex-textarea"
                placeholder="Provide helpful context for your audience..."
                value={description}
                disabled={isSubmitting}
                onChange={(e) => {
                  setDescription(e.target.value);
                  if (validation.description) {
                    setValidation((prev) => ({
                      ...prev,
                      description: undefined,
                    }));
                  }
                }}
              />
              {validation.description && (
                <p className="polvex-field__error" role="alert">
                  {validation.description}
                </p>
              )}
            </div>

            <div>
              <div className="polvex-field__label-row">
                <span className="polvex-field__label">
                  Answer options ({String(options.length)}/{String(MAX_OPTIONS)})
                </span>
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={isSubmitting || options.length >= MAX_OPTIONS}
                  onClick={addOption}
                >
                  + Add Option
                </Button>
              </div>

              <div
                className="polvex-options-list"
                style={{ marginTop: 'var(--space-3)' }}
              >
                {options.map((opt, idx) => (
                  <div key={opt.key} className="polvex-option-row">
                    <FormField
                      label={`Option ${String(idx + 1)}`}
                      placeholder={`Enter choice ${String(idx + 1)}`}
                      value={opt.value}
                      error={validation.optionErrors[idx]}
                      disabled={isSubmitting}
                      onChange={(e) => {
                        updateOptionValue(opt.key, e.target.value);
                      }}
                    />

                    <div className="polvex-option-row__remove">
                      <Button
                        size="md"
                        variant="ghost"
                        aria-label={`Remove option ${String(idx + 1)}`}
                        disabled={isSubmitting || options.length <= MIN_OPTIONS}
                        onClick={() => {
                          removeOption(opt.key);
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
              name="expiresAt"
              hint="Leave blank for manual close"
              value={expiresAtLocal}
              error={validation.expiresAt}
              disabled={isSubmitting}
              onChange={(e) => {
                setExpiresAtLocal(e.target.value);
                if (validation.expiresAt) {
                  setValidation((prev) => ({ ...prev, expiresAt: undefined }));
                }
              }}
            />

            <div className="polvex-page-header__actions">
              <Button type="submit" variant="primary" disabled={isSubmitting}>
                {isSubmitting ? 'Publishing Poll...' : 'Publish Poll'}
              </Button>
              <Button
                type="button"
                variant="secondary"
                disabled={isSubmitting}
                onClick={onCancel}
              >
                Cancel
              </Button>
            </div>
          </form>
        </Card>

        <Card
          className="polvex-preview-card"
          title="Live Poll Preview"
          subtitle="Participant view before publishing"
          headerAction={<Badge tone="accent">Preview</Badge>}
        >
          <div className="polvex-preview-question">{previewQuestion}</div>
          {previewDescription && (
            <p className="polvex-preview-description">{previewDescription}</p>
          )}

          <ul className="polvex-preview-options">
            {previewOptions.map((opt, idx) => (
              <li key={opt.key} className="polvex-preview-option">
                <span className="polvex-preview-option__index">
                  {String.fromCharCode(65 + idx)}
                </span>
                <span>{opt.label}</span>
              </li>
            ))}
          </ul>

          <div className="polvex-poll-card__meta">
            <span>Status: Open on publish</span>
            <span>
              {expiresAtLocal.trim()
                ? `Expires: ${formatDateTime(new Date(expiresAtLocal).toISOString())}`
                : 'No automatic expiration'}
            </span>
          </div>
        </Card>
      </div>
    </div>
  );
}
