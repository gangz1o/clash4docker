import { Dialog } from '@base-ui/react/dialog';
import { X } from 'lucide-react';
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';

interface InspectorDrawerProps {
  open: boolean;
  title: string;
  subtitle?: string;
  dirty?: boolean;
  onClose: () => void;
  footer?: ReactNode;
  children: ReactNode;
}

export function InspectorDrawer({
  open,
  title,
  subtitle,
  dirty = false,
  onClose,
  footer,
  children,
}: InspectorDrawerProps) {
  const [confirmOpen, setConfirmOpen] = useState(false);

  useEffect(() => {
    if (!open) setConfirmOpen(false);
  }, [open]);

  const requestClose = useCallback(() => {
    if (dirty) {
      setConfirmOpen(true);
      return;
    }
    onClose();
  }, [dirty, onClose]);

  return (
    <>
      <Dialog.Root
        open={open}
        onOpenChange={(next) => {
          if (!next) requestClose();
        }}
      >
        <Dialog.Portal>
          <Dialog.Backdrop className="ui-backdrop z-50" />
          <Dialog.Viewport className="fixed inset-0 z-50 flex items-end sm:items-stretch sm:justify-end">
            <Dialog.Popup className="ui-drawer-popup relative w-full sm:max-w-[520px] max-h-[92dvh] sm:max-h-none sm:h-full rounded-t-panel sm:rounded-none border-t sm:border-t-0 sm:border-l flex flex-col outline-none">
              <div className="sm:hidden pt-2.5 pb-0.5 flex justify-center shrink-0" aria-hidden="true">
                <span className="w-9 h-1 rounded-full bg-faint" />
              </div>
              <header className="flex items-start justify-between gap-3 px-4 sm:px-5 py-3.5 border-b border-line shrink-0">
                <div className="min-w-0">
                  <Dialog.Title className="text-md font-semibold tracking-[-0.02em] text-ink m-0 truncate">
                    {title}
                  </Dialog.Title>
                  {subtitle ? (
                    <Dialog.Description className="text-xs text-quiet mt-0.5 mb-0 line-clamp-2 sm:truncate">
                      {subtitle}
                    </Dialog.Description>
                  ) : null}
                </div>
                <Button
                  size="icon-sm"
                  variant="ghost"
                  onClick={requestClose}
                  aria-label="关闭抽屉"
                  tooltip="关闭 (Esc)"
                  tooltipSide="left"
                >
                  <X className="w-4 h-4" />
                </Button>
              </header>
              <div className="flex-1 overflow-y-auto overscroll-contain px-4 sm:px-5 py-4 space-y-4">
                {children}
              </div>
              {footer ? (
                <footer className="px-4 sm:px-5 pt-3 pb-[calc(0.875rem+env(safe-area-inset-bottom,0px))] sm:py-3.5 border-t border-line bg-canvas flex flex-wrap items-center justify-end gap-2 shrink-0">
                  {footer}
                </footer>
              ) : null}
            </Dialog.Popup>
          </Dialog.Viewport>
        </Dialog.Portal>
      </Dialog.Root>

      <ConfirmDialog
        open={confirmOpen}
        title="放弃未保存的更改？"
        description="有未保存的更改，确定放弃并关闭吗？"
        confirmText="放弃并关闭"
        cancelText="继续编辑"
        tone="warn"
        onCancel={() => setConfirmOpen(false)}
        onConfirm={() => {
          setConfirmOpen(false);
          onClose();
        }}
      />
    </>
  );
}
