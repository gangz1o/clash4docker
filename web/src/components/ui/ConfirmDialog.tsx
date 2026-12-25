import { AlertTriangle, Info, ShieldAlert } from 'lucide-react';
import { useEffect, useId, useRef } from 'react';
import { createPortal } from 'react-dom';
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

const FOCUSABLE =
  'button:not([disabled]), a[href], input:not([disabled]), [tabindex]:not([tabindex="-1"])';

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
  const titleId = useId();
  const descId = useId();
  const onCancelRef = useRef(onCancel);
  onCancelRef.current = onCancel;
  const dialogRef = useRef<HTMLDivElement | null>(null);
  const confirmBtnRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const prev = document.activeElement as HTMLElement | null;
    const raf = window.requestAnimationFrame(() => confirmBtnRef.current?.focus());

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onCancelRef.current();
        return;
      }
      if (e.key === 'Tab' && dialogRef.current) {
        const list = Array.from(dialogRef.current.querySelectorAll<HTMLElement>(FOCUSABLE));
        if (list.length === 0) return;
        const first = list[0];
        const last = list[list.length - 1];
        const active = document.activeElement as HTMLElement | null;
        if (e.shiftKey) {
          if (!active || active === first || !dialogRef.current.contains(active)) {
            e.preventDefault();
            last.focus();
          }
        } else if (!active || active === last || !dialogRef.current.contains(active)) {
          e.preventDefault();
          first.focus();
        }
      }
    };

    window.addEventListener('keydown', onKeyDown, true);
    return () => {
      window.cancelAnimationFrame(raf);
      window.removeEventListener('keydown', onKeyDown, true);
      prev?.focus?.();
    };
  }, [open]);

  if (!open) return null;

  const iconTone =
    tone === 'danger'
      ? 'bg-st-err-bg text-st-err-tx border-st-err-bd'
      : tone === 'warn'
        ? 'bg-st-warn-bg text-st-warn-tx border-st-warn-bd'
        : 'bg-brand-wash text-brand-ink border-brand-bd';

  const Icon = tone === 'danger' ? ShieldAlert : tone === 'warn' ? AlertTriangle : Info;

  return createPortal(
    <div className="fixed inset-0 z-[70] flex items-center justify-center p-4">
      <div
        className="overlay-scrim fixed inset-0"
        onClick={() => !busy && onCancel()}
        aria-hidden="true"
      />
      <div
        ref={dialogRef}
        role="alertdialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description ? descId : undefined}
        className="surface-dialog relative z-10 w-full max-w-sm p-5 space-y-4"
      >
        <div className="flex items-start gap-3">
          <span
            className={`w-9 h-9 rounded-full border grid place-items-center shrink-0 ${iconTone}`}
          >
            <Icon className="w-4 h-4" />
          </span>
          <div className="min-w-0">
            <h3 id={titleId} className="text-md font-semibold text-ink m-0 leading-snug">
              {title}
            </h3>
            {description ? (
              <p id={descId} className="text-sm text-ink-2 mt-1.5 mb-0 leading-relaxed">
                {description}
              </p>
            ) : null}
          </div>
        </div>

        <div className="flex items-center justify-end gap-2 pt-1">
          <Button size="sm" variant="secondary" disabled={busy} onClick={onCancel}>
            {cancelText}
          </Button>
          <button
            ref={confirmBtnRef}
            type="button"
            disabled={busy}
            onClick={onConfirm}
            className={`inline-flex items-center justify-center h-8 px-3 text-xs font-medium rounded-sm border transition-colors cursor-pointer disabled:opacity-50 ${
              tone === 'danger'
                ? 'bg-st-err-bg hover:opacity-90 text-st-err-tx border-st-err-bd'
                : tone === 'warn'
                  ? 'bg-st-warn-bg hover:opacity-90 text-st-warn-tx border-st-warn-bd'
                  : 'btn-primary'
            }`}
          >
            {busy ? '处理中...' : confirmText}
          </button>
        </div>
      </div>
    </div>,
    document.body,
  );
}
