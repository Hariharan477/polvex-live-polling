export type PollStatus = 'open' | 'closed';

export interface PollOption {
  readonly id: string;
  readonly text: string;
}

export interface Poll {
  readonly id: string;
  readonly shareId: string;
  readonly question: string;
  readonly description: string;
  readonly options: readonly PollOption[];
  readonly creatorId: string;
  readonly status: PollStatus;
  readonly isExpired: boolean;
  readonly createdAt: string;
  readonly updatedAt: string;
  readonly expiresAt?: string;
}

export interface PublicPoll {
  readonly shareId: string;
  readonly question: string;
  readonly description: string;
  readonly options: readonly PollOption[];
  readonly status: PollStatus;
  readonly isExpired: boolean;
  readonly createdAt: string;
  readonly expiresAt?: string;
}

export interface PollListResponse {
  readonly polls: readonly Poll[];
  readonly page: number;
  readonly limit: number;
  readonly total: number;
  readonly totalPages: number;
}

export interface CreatePollPayload {
  readonly question: string;
  readonly description: string;
  readonly options: readonly string[];
  readonly expiresAt?: string;
}

export interface UpdatePollPayload {
  readonly question?: string;
  readonly description?: string;
  readonly options?: readonly string[];
  readonly expiresAt?: string;
  readonly clearExpiresAt?: boolean;
}

export interface OptionResult {
  readonly optionId: string;
  readonly text: string;
  readonly votes: number;
  readonly percentage: number;
}

export interface PollResults {
  readonly shareId: string;
  readonly question: string;
  readonly status: PollStatus;
  readonly isExpired: boolean;
  readonly totalVotes: number;
  readonly options: readonly OptionResult[];
  readonly hasVoted: boolean;
  readonly votedOptionId?: string;
}

export interface SubmitVoteResponse {
  readonly message: string;
  readonly results: PollResults;
}

export type RealtimeConnectionStatus =
  | 'connecting'
  | 'live'
  | 'reconnecting'
  | 'fallback';

export interface PollRealtimeEvent {
  readonly type: 'results_snapshot' | 'vote_update';
  readonly pollId: string;
  readonly shareId: string;
  readonly question: string;
  readonly status: PollStatus;
  readonly isExpired: boolean;
  readonly totalVotes: number;
  readonly options: readonly OptionResult[];
  readonly timestamp: string;
}

export interface RecentPollSummary {
  readonly id: string;
  readonly shareId: string;
  readonly question: string;
  readonly status: PollStatus;
  readonly isExpired: boolean;
  readonly optionCount: number;
  readonly totalVotes: number;
  readonly createdAt: string;
  readonly expiresAt?: string;
}

export interface PollSummary {
  readonly totalPolls: number;
  readonly activePolls: number;
  readonly closedPolls: number;
  readonly totalVotes: number;
  readonly recentPolls: readonly RecentPollSummary[];
}
