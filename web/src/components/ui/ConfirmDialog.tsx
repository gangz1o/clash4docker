import { AlertDialog } from '@base-ui/react/alert-dialog';
import { AlertTriangle, Info, ShieldAlert } from 'lucide-react';
import { Button } from '@/components/ui/Button';

export interface ConfirmDialogProps {
  open: boolean;
  title: string;
  description?: string;
  confirmText?: string;
  cancelText?: string;
  tone?: 'danger' | 'warn' | 'primary';
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

export function ConfirmDialog({
  open,
  title,
  description,
  confirmText = '确认',
  cancelText = '取消',
  tone = 'danger',
  busy = false,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  const iconTone =
    tone === 'danger'
      ? 'bg-st-err-bg text-st-err-tx border-st-err-bd'
      : tone === 'warn'
        ? 'bg-st-warn-bg text-st-warn-tx border-st-warn-bd'
        : 'bg-brand-wash text-brand-ink border-brand-bd';

  const Icon = tone === 'danger' ? ShieldAlert : tone === 'warn' ? AlertTriangle : Info;
  const confirmVariant = tone === 'danger' ? 'danger' : 'primary';

  return (
    <AlertDialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next && !busy) onCancel();
      }}
    >
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className="ui-backdrop z-[70]" />
        <AlertDialog.Viewport className="fixed inset-0 z-[70] flex items-center justify-center p-4">
          <AlertDialog.Popup className="ui-dialog-popup relative w-full max-w-sm p-5 space-y-4 outline-none">
            <div className="flex items-start gap-3">
              <span
                className={`w-9 h-9 rounded-md border grid place-items-center shrink-0 ${iconTone}`}
              >
                <Icon className="w-4 h-4" aria-hidden="true" />
              </span>
              <div className="min-w-0">
                <AlertDialog.Title className="text-md font-semibold text-ink m-0 leading-snug">
                  {title}
                </AlertDialog.Title>
                {description ? (
                  <AlertDialog.Description className="text-sm text-ink-2 mt-1.5 mb-0 leading-relaxed">
                    {description}
                  </AlertDialog.Description>
                ) : null}
              </div>
            </div>

            <div className="flex items-center justify-end gap-2 pt-1">
              <AlertDialog.Close
                render={
                  <Button size="sm" variant="secondary" disabled={busy}>
                    {cancelText}
                  </Button>
                }
              />
              <Button
                size="sm"
                variant={confirmVariant}
                disabled={busy}
                onClick={onConfirm}
                className={
                  tone === 'warn'
                    ? 'bg-st-warn-bg hover:opacity-90 text-st-warn-tx border-st-warn-bd'
                    : undefined
                }
              >
                {busy ? '处理中...' : confirmText}
              </Button>
            </div>
          </AlertDialog.Popup>
        </AlertDialog.Viewport>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  );
}
