import { Dialog } from '@base-ui/react/dialog';
import { Popover as BasePopover } from '@base-ui/react/popover';
import { X } from 'lucide-react';
import { useEffect, useState, type ReactNode, type RefObject } from 'react';
import { Button } from '@/components/ui/Button';
import { cn } from '@/lib/cn';

export interface PopoverProps {
  open: boolean;
  onClose: () => void;
  anchorRef: RefObject<HTMLElement | null>;
  align?: 'left' | 'right';
  placement?: 'rail' | 'bottom-left' | 'bottom-right';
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
  const [isMobile, setIsMobile] = useState(() =>
    typeof window !== 'undefined' ? window.matchMedia('(max-width: 639px)').matches : false,
  );

  useEffect(() => {
    const mql = window.matchMedia('(max-width: 639px)');
    const onChange = (e: MediaQueryListEvent) => setIsMobile(e.matches);
    setIsMobile(mql.matches);
    mql.addEventListener('change', onChange);
    return () => mql.removeEventListener('change', onChange);
  }, []);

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

  const side = resolvedPlacement === 'rail' ? 'right' : 'bottom';
  const popAlign =
    resolvedPlacement === 'rail'
      ? 'end'
      : resolvedPlacement === 'bottom-right'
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
