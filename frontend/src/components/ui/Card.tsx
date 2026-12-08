import type { ReactNode } from 'react';
import './Card.css';

export interface CardProps {
  readonly title?: string;
  readonly subtitle?: string;
  readonly headerAction?: ReactNode;
  readonly interactive?: boolean;
  readonly className?: string;
  readonly children: ReactNode;
}

export function Card({
  title,
  subtitle,
  headerAction,
  interactive = false,
  className = '',
  children,
}: CardProps) {
  const classes = [
    'polvex-card',
    interactive ? 'polvex-card--interactive' : '',
    className,
  ]
    .filter(Boolean)
    .join(' ');

  const hasHeader = Boolean(title ?? subtitle ?? headerAction);

  return (
    <section className={classes}>
      {hasHeader && (
        <header className="polvex-card__header">
          <div>
            {title && <h2 className="polvex-card__title">{title}</h2>}
            {subtitle && <p className="polvex-card__subtitle">{subtitle}</p>}
          </div>
          {headerAction && <div>{headerAction}</div>}
        </header>
      )}
      <div className="polvex-card__body">{children}</div>
    </section>
  );
}
