import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';

interface CardProps {
  children: ReactNode;
  className?: string;
}

export function Card({ children, className = '' }: CardProps) {
  return <section className={cn('surface-card p-4 sm:p-5', className)}>{children}</section>;
}

interface CardHeaderProps {
  title: string;
  description?: string;
  actions?: ReactNode;
}

export function CardHeader({ title, description, actions }: CardHeaderProps) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-2.5 sm:gap-3 mb-3.5 sm:mb-4">
      <div className="min-w-0">
        <h2 className="text-md font-semibold tracking-[-0.015em] text-ink m-0">{title}</h2>
        {description ? <p className="text-xs sm:text-sm text-ink-2 mt-0.5 mb-0">{description}</p> : null}
      </div>
      {actions ? (
        <div className="flex flex-wrap items-center gap-2 min-w-0 max-w-full">{actions}</div>
      ) : null}
    </div>
  );
}
