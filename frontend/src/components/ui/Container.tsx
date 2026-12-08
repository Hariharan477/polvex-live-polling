import type { ReactNode } from 'react';
import './Container.css';

export interface ContainerProps {
  readonly className?: string;
  readonly children: ReactNode;
}

export function Container({ className = '', children }: ContainerProps) {
  return (
    <div className={['polvex-container', className].filter(Boolean).join(' ')}>
      {children}
    </div>
  );
}
