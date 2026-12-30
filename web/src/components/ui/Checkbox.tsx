import { Checkbox as BaseCheckbox } from '@base-ui/react/checkbox';
import { Check } from 'lucide-react';
import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';

export interface CheckboxProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  label?: ReactNode;
  description?: string;
  disabled?: boolean;
  className?: string;
  'aria-label'?: string;
}

export function Checkbox({
  checked,
  onCheckedChange,
  label,
  description,
  disabled = false,
  className,
  'aria-label': ariaLabel,
}: CheckboxProps) {
  const box = (
    <BaseCheckbox.Root
      checked={checked}
      disabled={disabled}
      aria-label={!label ? ariaLabel : undefined}
      onCheckedChange={(next) => onCheckedChange(Boolean(next))}
      className={cn(
        'inline-flex items-center justify-center w-4 h-4 rounded-xs border border-transparent bg-well-hover text-brand-fg transition-colors shrink-0 cursor-pointer hover:bg-faint/70 data-[checked]:bg-brand data-[checked]:border-brand disabled:opacity-50 disabled:cursor-not-allowed',
        !label && className,
      )}
    >
      <BaseCheckbox.Indicator className="inline-flex items-center justify-center">
        <Check className="w-3 h-3 stroke-[2.75]" aria-hidden="true" />
      </BaseCheckbox.Indicator>
    </BaseCheckbox.Root>
  );

  if (!label) return box;

  return (
    <label
      className={cn(
        'inline-flex items-center gap-2 text-xs text-ink select-none',
        disabled ? 'opacity-50 cursor-not-allowed' : 'cursor-pointer',
        className,
      )}
    >
      {box}
      <span className="min-w-0 leading-snug">
        <span>{label}</span>
        {description ? <span className="block text-2xs text-quiet">{description}</span> : null}
      </span>
    </label>
  );
}
