import { Collapsible as BaseCollapsible } from '@base-ui/react/collapsible';
import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';

interface CollapsibleProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  className?: string;
  children: ReactNode;
}

export function Collapsible({ open, onOpenChange, className, children }: CollapsibleProps) {
  return (
    <BaseCollapsible.Root
      open={open}
      onOpenChange={(next) => onOpenChange(next)}
      className={className}
    >
      {children}
    </BaseCollapsible.Root>
  );
}

export function CollapsibleTrigger({
  className,
  disabled,
  children,
  'aria-label': ariaLabel,
}: {
  className?: string;
  disabled?: boolean;
  children: ReactNode;
  'aria-label'?: string;
}) {
  return (
    <BaseCollapsible.Trigger
      type="button"
      disabled={disabled}
      aria-label={ariaLabel}
      className={className}
    >
      {children}
    </BaseCollapsible.Trigger>
  );
}

export function CollapsiblePanel({
  className,
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  return (
    <BaseCollapsible.Panel className={cn('ui-collapsible-panel', className)}>
      {children}
    </BaseCollapsible.Panel>
  );
}
