export type WorkspaceSectionId =
  | 'polls'
  | 'create-poll'
  | 'poll-details'
  | 'overview'
  | 'diagnostics';

export interface NavItem {
  readonly id: WorkspaceSectionId;
  readonly label: string;
  readonly description: string;
  readonly badge?: string;
}
