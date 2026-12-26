import { Switch as BaseSwitch } from '@base-ui/react/switch';
import { useId } from 'react';
import { cn } from '@/lib/cn';

export interface SwitchProps {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label?: string;
  description?: string;
  disabled?: boolean;
  className?: string;
  'aria-label'?: string;
}

export function Switch({
  checked,
  onChange,
  label,
  description,
  disabled,
  className,
  'aria-label': ariaLabel,
}: SwitchProps) {
  const labelId = useId();
  const descId = useId();

  const control = (
    <BaseSwitch.Root
      checked={checked}
      disabled={disabled}
      onCheckedChange={(next) => onChange(next)}
      aria-labelledby={label ? labelId : undefined}
      aria-describedby={description ? descId : undefined}
      aria-label={!label ? ariaLabel : undefined}
      className={cn(
        'relative inline-flex shrink-0 items-center w-9 h-5 rounded-full border border-transparent p-0.5 transition-colors cursor-pointer bg-well-hover data-[checked]:bg-brand disabled:opacity-50 disabled:cursor-not-allowed',
        !label && className,
      )}
    >
      <BaseSwitch.Thumb className="block w-4 h-4 rounded-full bg-switch-thumb shadow-thumb transition-transform translate-x-0 data-[checked]:translate-x-4" />
    </BaseSwitch.Root>
  );

  if (!label) return control;

  return (
    <div className={cn('flex items-center justify-between gap-4 py-1.5', className)}>
      <div
        onClick={() => !disabled && onChange(!checked)}
        className={cn('min-w-0 select-none', disabled ? 'opacity-60' : 'cursor-pointer')}
      >
        <div id={labelId} className="text-sm font-medium text-ink">
          {label}
        </div>
        {description ? (
          <div id={descId} className="text-xs text-quiet mt-0.5">
            {description}
          </div>
        ) : null}
      </div>
      {control}
    </div>
  );
}
