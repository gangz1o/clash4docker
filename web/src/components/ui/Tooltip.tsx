import { Tooltip as BaseTooltip } from '@base-ui/react/tooltip';
import type { ReactElement, ReactNode } from 'react';
import { cn } from '@/lib/cn';

export function TooltipProvider({ children }: { children: ReactNode }) {
  return (
    <BaseTooltip.Provider delay={260} closeDelay={70}>
      {children}
    </BaseTooltip.Provider>
  );
}

export interface TooltipProps {
  content?: ReactNode;
  side?: 'top' | 'bottom' | 'left' | 'right';
  align?: 'start' | 'center' | 'end';
  sideOffset?: number;
  disabled?: boolean;
  className?: string;
  children: ReactElement;
}

export function Tooltip({
  content,
  side = 'top',
  align = 'center',
  sideOffset = 6,
  disabled = false,
  className,
  children,
}: TooltipProps) {
  if (disabled || content === undefined || content === null || content === '') {
    return children;
  }

  return (
    <BaseTooltip.Root>
      <BaseTooltip.Trigger render={children} />
      <BaseTooltip.Portal>
        <BaseTooltip.Positioner side={side} align={align} sideOffset={sideOffset} className="z-[90]">
          <BaseTooltip.Popup className={cn('ui-tooltip-popup', className)}>
            {content}
          </BaseTooltip.Popup>
        </BaseTooltip.Positioner>
      </BaseTooltip.Portal>
    </BaseTooltip.Root>
  );
}
