import { Tabs } from '@base-ui/react/tabs';
import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';

export interface SegmentedOption<T extends string> {
  value: T;
  label: ReactNode;
}

interface SegmentedControlProps<T extends string> {
  options: SegmentedOption<T>[];
  value: T;
  onChange: (value: T) => void;
  soft?: boolean;
  fullWidth?: boolean;
  disabled?: boolean;
  className?: string;
  'aria-label'?: string;
}

export function SegmentedControl<T extends string>({
  options,
  value,
  onChange,
  soft = false,
  fullWidth = false,
  disabled = false,
  className,
  'aria-label': ariaLabel,
}: SegmentedControlProps<T>) {
  return (
    <Tabs.Root
      value={value}
      onValueChange={(next) => {
        if (typeof next === 'string' && !disabled) {
          onChange(next as T);
        }
      }}
      className={cn(fullWidth ? 'block w-full' : 'inline-block max-w-full', className)}
    >
      <Tabs.List
        aria-label={ariaLabel}
        className={cn(
          'ui-tabs-list max-w-full overflow-x-auto no-scrollbar',
          fullWidth && 'is-full w-full',
          soft && 'is-soft',
        )}
      >
        {options.map((opt) => (
          <Tabs.Tab
            key={opt.value}
            value={opt.value}
            disabled={disabled}
            onClick={(e) => {
              e.currentTarget.scrollIntoView({
                behavior: 'smooth',
                inline: 'nearest',
                block: 'nearest',
              });
            }}
            className="ui-tabs-tab shrink-0"
          >
            {opt.label}
          </Tabs.Tab>
        ))}
        <Tabs.Indicator className="ui-tabs-indicator" />
      </Tabs.List>
    </Tabs.Root>
  );
}
