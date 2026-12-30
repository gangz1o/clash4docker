import { Dialog } from '@base-ui/react/dialog';
import { Popover as BasePopover } from '@base-ui/react/popover';
import { X } from 'lucide-react';
import { useEffect, useState, type ReactNode, type RefObject } from 'react';
import { Button } from '@/components/ui/Button';
import { cn } from '@/lib/cn';
import { getMediaQuerySnapshot, subscribeMediaQuery } from '@/lib/mediaQuery';

const MOBILE_QUERY = '(max-width: 639px)';

export interface PopoverProps {
  open: boolean;
  onClose: () => void;
  anchorRef: RefObject<HTMLElement | null>;
  align?: 'left' | 'right';
  placement?: 'rail' | 'bottom-left' | 'bottom-right' | 'top-right';
  widthClass?: string;
  width?: number;
  mobileTitle?: string;
  ariaLabel?: string;
  children: ReactNode;
}

export function Popover({
  open,
  onClose,
  anchorRef,
  align = 'left',
  placement,
  widthClass,
  width = 328,
  mobileTitle,
  ariaLabel,
  children,
}: PopoverProps) {
  const [, setMqlTick] = useState(0);

  useEffect(() => {
    if (!open) return;
    return subscribeMediaQuery(MOBILE_QUERY, () => setMqlTick((n) => n + 1));
  }, [open]);

  // Synchronously read breakpoint on open to prevent a 1-frame desktop-to-mobile flash.
  const isMobile = open ? getMediaQuerySnapshot(MOBILE_QUERY, false) : false;

  const resolvedPlacement =
    placement ?? (align === 'right' ? 'bottom-right' : 'bottom-left');
  const label = ariaLabel || mobileTitle || '弹出面板';

  if (isMobile) {
    return (
      <Dialog.Root
        open={open}
        onOpenChange={(next) => {
          if (!next) onClose();
        }}
      >
        <Dialog.Portal>
          <Dialog.Backdrop className="ui-backdrop z-50" />
          <Dialog.Viewport className="fixed inset-0 z-50 flex items-end justify-center">
            <Dialog.Popup
              aria-label={label}
              className="ui-drawer-popup relative w-full max-h-[84dvh] overflow-y-auto overscroll-contain rounded-t-panel p-4 pb-[calc(1rem+env(safe-area-inset-bottom,0px))] outline-none"
            >
              <div className="w-9 h-1 rounded-full bg-faint mx-auto mb-3" aria-hidden="true" />
              {mobileTitle ? (
                <div className="flex items-center justify-between gap-2 pb-2.5 mb-2">
                  <Dialog.Title className="text-sm font-semibold text-ink truncate m-0">
                    {mobileTitle}
                  </Dialog.Title>
                  <Dialog.Close
                    render={
                      <Button size="icon-xs" variant="ghost" aria-label="关闭弹窗">
                        <X className="w-4 h-4" />
                      </Button>
                    }
                  />
                </div>
              ) : null}
              {children}
            </Dialog.Popup>
          </Dialog.Viewport>
        </Dialog.Portal>
      </Dialog.Root>
    );
  }

  const side = resolvedPlacement === 'rail' ? 'right' : resolvedPlacement === 'top-right' ? 'top' : 'bottom';
  const popAlign =
    resolvedPlacement === 'rail'
      ? 'end'
      : resolvedPlacement === 'bottom-right' || resolvedPlacement === 'top-right'
        ? 'end'
        : 'start';

  return (
    <BasePopover.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <BasePopover.Portal>
        <BasePopover.Positioner
          anchor={anchorRef}
          side={side}
          align={popAlign}
          sideOffset={resolvedPlacement === 'rail' ? 10 : 8}
          collisionPadding={12}
          className="z-[60]"
        >
          <BasePopover.Popup
            aria-label={label}
            style={widthClass ? undefined : { width: `${width}px` }}
            className={cn(
              'ui-popover-popup p-3.5 max-h-[calc(100dvh-24px)] max-w-[calc(100vw-24px)] overflow-y-auto overscroll-contain outline-none',
              widthClass,
            )}
          >
            {children}
          </BasePopover.Popup>
        </BasePopover.Positioner>
      </BasePopover.Portal>
    </BasePopover.Root>
  );
}
