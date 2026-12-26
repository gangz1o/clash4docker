import type { MouseEventHandler, ReactNode } from 'react';
import { Tooltip } from '@/components/ui/Tooltip';
import { cn } from '@/lib/cn';

export type BadgeTone = 'ok' | 'warn' | 'err' | 'info' | 'ai' | 'mute' | 'brand';
export type BadgeVariant = 'pill' | 'tag';
export type BadgeSize = 'sm' | 'xs';

interface BadgeProps {
  tone?: BadgeTone;
  variant?: BadgeVariant;
  size?: BadgeSize;
  dot?: boolean;
  children: ReactNode;
  className?: string;
  title?: string;
  tooltip?: ReactNode;
  onClick?: MouseEventHandler<HTMLButtonElement>;
  disabled?: boolean;
  ariaExpanded?: boolean;
}

export function Badge({
  tone = 'mute',
  variant = 'pill',
  size = 'sm',
  dot = false,
  children,
  className,
  title,
  tooltip,
  onClick,
  disabled,
  ariaExpanded,
}: BadgeProps) {
  const cls = cn(
    'ui-badge',
    `tone-${tone}`,
    variant === 'tag' && 'is-tag',
    size === 'xs' && 'is-xs',
    onClick && 'is-interactive',
    className,
  );

  const content = (
    <>
      {dot ? <span className="ui-badge-dot" aria-hidden="true" /> : null}
      {children}
    </>
  );

  const tip = tooltip ?? title;
  const el = onClick ? (
    <button
      type="button"
      disabled={disabled}
      aria-expanded={ariaExpanded}
      onClick={onClick}
      className={cls}
    >
      {content}
    </button>
  ) : (
    <span className={cls}>{content}</span>
  );

  return tip ? <Tooltip content={tip}>{el}</Tooltip> : el;
}
