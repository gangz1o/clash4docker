import type { MouseEventHandler, ReactNode } from 'react';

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
  className = '',
  title,
  onClick,
  disabled,
  ariaExpanded,
}: BadgeProps) {
  const cls = [
    'ui-badge',
    `tone-${tone}`,
    variant === 'tag' ? 'is-tag' : '',
    size === 'xs' ? 'is-xs' : '',
    onClick ? 'is-interactive' : '',
    className,
  ]
    .filter(Boolean)
    .join(' ');

  const content = (
    <>
      {dot ? <span className="ui-badge-dot" aria-hidden="true" /> : null}
      {children}
    </>
  );

  if (onClick) {
    return (
      <button
        type="button"
        title={title}
        disabled={disabled}
        aria-expanded={ariaExpanded}
        onClick={onClick}
        className={cls}
      >
        {content}
      </button>
    );
  }

  return (
    <span title={title} className={cls}>
      {content}
    </span>
  );
}
