export type WorkspaceSectionId =
  | 'overview'
  | 'presenter'
  | 'audience'
  | 'diagnostics';

export interface NavItem {
  readonly id: WorkspaceSectionId;
  readonly label: string;
  readonly description: string;
  readonly badge?: string;
}
