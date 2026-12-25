import type { ButtonHTMLAttributes, ReactNode } from 'react';

export type PillChipTone = 'ink' | 'brand';

interface PillChipProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  active?: boolean;
  tone?: PillChipTone;
  children: ReactNode;
}

export function PillChip({
  active = false,
  tone = 'ink',
  className = '',
  children,
  ...rest
}: PillChipProps) {
  return (
    <button
      type={rest.type ?? 'button'}
      aria-pressed={active}
      className={`pill-chip is-${tone} ${active ? 'is-active' : ''} ${className}`}
      {...rest}
    >
      {children}
    </button>
  );
}
