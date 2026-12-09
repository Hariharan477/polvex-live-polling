export type WorkspaceSectionId =
  | 'overview'
  | 'polls'
  | 'create-poll'
  | 'poll-details'
  | 'poll-results';

export interface NavItem {
  readonly id: WorkspaceSectionId;
  readonly label: string;
  readonly description: string;
  readonly badge?: string;
}
