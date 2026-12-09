import { apiDelete, apiGet, apiPatch, apiPost } from '@/services/apiClient';
import { getAppEnvironment } from '@/utils/env';
import type {
  CreatePollPayload,
  Poll,
  PollListResponse,
  PollResults,
  PollSummary,
  PublicPoll,
  SubmitVoteResponse,
  UpdatePollPayload,
} from '@/types/poll';

interface SinglePollEnvelope {
  readonly poll: Poll;
}

interface PublicPollEnvelope {
  readonly poll: PublicPoll;
}

interface PollResultsEnvelope {
  readonly results: PollResults;
}

interface PollSummaryEnvelope {
  readonly summary: PollSummary;
}

export async function getPollSummary(
  signal?: AbortSignal,
): Promise<PollSummary> {
  const res = await apiGet<PollSummaryEnvelope>(
    '/polls/summary',
    signal ? { signal } : undefined,
  );
  return res.summary;
}

export async function createPoll(payload: CreatePollPayload): Promise<Poll> {
  const res = await apiPost<SinglePollEnvelope>('/polls', payload);
  return res.poll;
}

export async function listMyPolls(
  page = 1,
  limit = 6,
  signal?: AbortSignal,
): Promise<PollListResponse> {
  const query = `?page=${String(page)}&limit=${String(limit)}`;
  return apiGet<PollListResponse>(
    `/polls${query}`,
    signal ? { signal } : undefined,
  );
}

export async function getPollById(
  id: string,
  signal?: AbortSignal,
): Promise<Poll> {
  const res = await apiGet<SinglePollEnvelope>(
    `/polls/${encodeURIComponent(id)}`,
    signal ? { signal } : undefined,
  );
  return res.poll;
}

export async function getPublicPollByShareId(
  shareId: string,
  signal?: AbortSignal,
): Promise<PublicPoll> {
  const res = await apiGet<PublicPollEnvelope>(
    `/polls/share/${encodeURIComponent(shareId)}`,
    signal ? { signal } : undefined,
  );
  return res.poll;
}

export async function updatePoll(
  id: string,
  payload: UpdatePollPayload,
): Promise<Poll> {
  const res = await apiPatch<SinglePollEnvelope>(
    `/polls/${encodeURIComponent(id)}`,
    payload,
  );
  return res.poll;
}

export async function closePoll(id: string): Promise<Poll> {
  const res = await apiPatch<SinglePollEnvelope>(
    `/polls/${encodeURIComponent(id)}/close`,
  );
  return res.poll;
}

export async function deletePoll(id: string): Promise<void> {
  await apiDelete<{ readonly message: string }>(
    `/polls/${encodeURIComponent(id)}`,
  );
}

export async function getPollResultsByShareId(
  shareId: string,
  signal?: AbortSignal,
): Promise<PollResults> {
  const res = await apiGet<PollResultsEnvelope>(
    `/polls/share/${encodeURIComponent(shareId)}/results`,
    signal ? { signal } : undefined,
  );
  return res.results;
}

export async function submitVote(
  shareId: string,
  optionId: string,
): Promise<SubmitVoteResponse> {
  return apiPost<SubmitVoteResponse>(
    `/polls/share/${encodeURIComponent(shareId)}/votes`,
    { optionId },
  );
}

export function buildPollWebSocketUrl(shareId: string): string {
  const { apiBaseUrl } = getAppEnvironment();
  const basePathPrefix = '/polls/share/' + encodeURIComponent(shareId) + '/ws';
  if (typeof window === 'undefined') {
    return `${apiBaseUrl}${basePathPrefix}`;
  }
  const resolved = new URL(apiBaseUrl, window.location.origin);
  resolved.protocol = resolved.protocol === 'https:' ? 'wss:' : 'ws:';
  const basePath = resolved.pathname.endsWith('/')
    ? resolved.pathname.slice(0, -1)
    : resolved.pathname;
  resolved.pathname = `${basePath}${basePathPrefix}`;
  resolved.search = '';
  resolved.hash = '';
  return resolved.toString();
}
