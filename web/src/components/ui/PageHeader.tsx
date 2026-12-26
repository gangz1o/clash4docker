import type { ReactNode } from 'react';

interface PageHeaderProps {
  title: string;
  subtitle?: ReactNode;
  actions?: ReactNode;
  className?: string;
}

export function PageHeader({ title, subtitle, actions, className = '' }: PageHeaderProps) {
  return (
    <div className={`flex flex-wrap items-end justify-between gap-2.5 sm:gap-3 ${className}`}>
      <div className="min-w-0 max-w-full">
        <h1 className="text-lg sm:text-xl font-semibold tracking-[-0.03em] text-ink m-0">{title}</h1>
        {subtitle ? (
          <p className="text-xs sm:text-sm font-normal text-ink-2 mt-1 mb-0 tabular break-words">{subtitle}</p>
        ) : null}
      </div>
      {actions ? (
        <div className="flex items-center gap-2 flex-wrap min-w-0 max-w-full">{actions}</div>
      ) : null}
    </div>
  );
}
