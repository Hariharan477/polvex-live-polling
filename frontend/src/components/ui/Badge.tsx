import type { ReactNode } from 'react';
import './Badge.css';

export type BadgeTone = 'neutral' | 'accent' | 'success' | 'warning' | 'error';

export interface BadgeProps {
  readonly tone?: BadgeTone;
  readonly showDot?: boolean;
  readonly children: ReactNode;
}

export function Badge({
  tone = 'neutral',
  showDot = false,
  children,
}: BadgeProps) {
  return (
    <span className={`polvex-badge polvex-badge--${tone}`}>
      {showDot && <span className="polvex-badge__dot" aria-hidden="true" />}
      {children}
    </span>
  );
}
