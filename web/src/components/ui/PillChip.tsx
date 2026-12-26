import type { ButtonHTMLAttributes, ReactNode } from 'react';
import { Tooltip } from '@/components/ui/Tooltip';
import { cn } from '@/lib/cn';

export type PillChipTone = 'ink' | 'brand';

interface PillChipProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  active?: boolean;
  tone?: PillChipTone;
  tooltip?: ReactNode;
  children: ReactNode;
}

export function PillChip({
  active = false,
  tone = 'ink',
  tooltip,
  title,
  className,
  children,
  ...rest
}: PillChipProps) {
  const tip = tooltip ?? title;
  const btn = (
    <button
      type={rest.type ?? 'button'}
      aria-pressed={active}
      className={cn('pill-chip', `is-${tone}`, active && 'is-active', className)}
      {...rest}
    >
      {children}
    </button>
  );

  return tip ? <Tooltip content={tip}>{btn}</Tooltip> : btn;
}
