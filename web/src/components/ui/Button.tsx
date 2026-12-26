import { Button as BaseButton } from '@base-ui/react/button';
import type { ButtonHTMLAttributes, ReactNode, Ref } from 'react';
import { Tooltip } from '@/components/ui/Tooltip';
import { cn } from '@/lib/cn';

export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger';
export type ButtonSize = 'xs' | 'sm' | 'md' | 'icon' | 'icon-sm' | 'icon-xs';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  ref?: Ref<HTMLButtonElement>;
  variant?: ButtonVariant;
  size?: ButtonSize;
  tooltip?: ReactNode;
  tooltipSide?: 'top' | 'bottom' | 'left' | 'right';
  children: ReactNode;
}

const VARIANT_CLASSES: Record<ButtonVariant, string> = {
  primary: 'btn-primary shadow-card',
  secondary: 'bg-card hover:bg-well text-ink border-line-strong shadow-card',
  ghost: 'bg-transparent hover:bg-well text-ink-2 hover:text-ink border-transparent',
  danger: 'bg-st-err-bg hover:opacity-90 text-st-err-tx border-st-err-bd',
};

const SIZE_CLASSES: Record<ButtonSize, string> = {
  xs: 'h-7 px-2.5 text-2xs gap-1 rounded-sm',
  sm: 'h-8 px-3 text-xs gap-1.5 rounded-sm',
  md: 'h-9 px-3.5 text-sm gap-1.5 rounded-md',
  icon: 'h-9 w-9 p-0 rounded-md shrink-0',
  'icon-sm': 'h-8 w-8 p-0 rounded-sm shrink-0',
  'icon-xs': 'h-7 w-7 p-0 rounded-xs shrink-0',
};

export function Button({
  ref,
  variant = 'secondary',
  size = 'md',
  tooltip,
  tooltipSide = 'top',
  className,
  disabled,
  title,
  children,
  ...rest
}: ButtonProps) {
  const tipContent = tooltip ?? title;
  const buttonEl = (
    <BaseButton
      ref={ref}
      type={rest.type ?? 'button'}
      disabled={disabled}
      className={cn(
        'inline-flex items-center justify-center font-medium border transition-all cursor-pointer active:scale-[0.98] disabled:opacity-50 disabled:cursor-not-allowed disabled:active:scale-100 whitespace-nowrap select-none',
        VARIANT_CLASSES[variant],
        SIZE_CLASSES[size],
        className,
      )}
      {...rest}
    >
      {children}
    </BaseButton>
  );

  if (tipContent) {
    return (
      <Tooltip content={tipContent} side={tooltipSide}>
        {buttonEl}
      </Tooltip>
    );
  }
  return buttonEl;
}
