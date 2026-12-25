import { X } from 'lucide-react';
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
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

const FOCUSABLE_SELECTOR =
  'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

export function InspectorDrawer({
  open,
  title,
  subtitle,
  dirty = false,
  onClose,
  footer,
  children,
}: InspectorDrawerProps) {
  const prevFocusRef = useRef<HTMLElement | null>(null);
  const drawerRef = useRef<HTMLElement | null>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;
  const dirtyRef = useRef(dirty);
  dirtyRef.current = dirty;

  const [confirmOpen, setConfirmOpen] = useState(false);

  const requestClose = useCallback(() => {
    if (dirtyRef.current) {
      setConfirmOpen(true);
      return;
    }
    onCloseRef.current();
  }, []);

  useEffect(() => {
    if (!open) {
      setConfirmOpen(false);
      return;
    }

    prevFocusRef.current = document.activeElement as HTMLElement | null;
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';

    const focusTimer = window.requestAnimationFrame(() => {
      const root = drawerRef.current;
      if (!root) return;
      const first = root.querySelector<HTMLElement>(FOCUSABLE_SELECTOR);
      (first ?? root).focus();
    });

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.defaultPrevented) return;
      if (e.key === 'Escape') {
        e.preventDefault();
        requestClose();
        return;
      }
      if (e.key === 'Tab' && drawerRef.current) {
        const focusables = Array.from(
          drawerRef.current.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR),
        ).filter((el) => el.offsetParent !== null);
        if (focusables.length === 0) return;
        const first = focusables[0];
        const last = focusables[focusables.length - 1];
        const active = document.activeElement as HTMLElement | null;
        if (e.shiftKey) {
          if (!active || active === first || !drawerRef.current.contains(active)) {
            e.preventDefault();
            last.focus();
          }
        } else if (!active || active === last || !drawerRef.current.contains(active)) {
          e.preventDefault();
          first.focus();
        }
      }
    };

    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.cancelAnimationFrame(focusTimer);
      window.removeEventListener('keydown', onKeyDown);
      document.body.style.overflow = prevOverflow;
      prevFocusRef.current?.focus?.();
    };
  }, [open, requestClose]);

  if (!open) return null;

  return createPortal(
    <>
      <div className="fixed inset-0 z-50 flex justify-end">
        <div
          className="overlay-scrim fixed inset-0"
          onClick={requestClose}
          aria-hidden="true"
        />
        <aside
          ref={drawerRef}
          tabIndex={-1}
          role="dialog"
          aria-modal="true"
          aria-label={title}
          className="inspector-drawer relative z-10 w-full max-w-[520px] h-full bg-canvas border-l border-line-strong flex flex-col outline-none"
        >
          <header className="flex items-start justify-between gap-3 px-5 py-4 border-b border-line">
            <div className="min-w-0">
              <h3 className="text-md font-semibold tracking-[-0.015em] text-ink m-0 truncate">
                {title}
              </h3>
              {subtitle ? (
                <p className="text-xs text-quiet mt-0.5 mb-0 truncate">{subtitle}</p>
              ) : null}
            </div>
            <button
              type="button"
              onClick={requestClose}
              aria-label="关闭抽屉"
              className="w-8 h-8 rounded-full grid place-items-center text-ink-2 hover:text-ink hover:bg-well cursor-pointer border-0 bg-transparent transition-colors shrink-0"
            >
              <X className="w-4 h-4" />
            </button>
          </header>
          <div className="flex-1 overflow-y-auto px-5 py-4 space-y-4">{children}</div>
          {footer ? (
            <footer className="px-5 py-3.5 border-t border-line bg-canvas flex items-center justify-end gap-2">
              {footer}
            </footer>
          ) : null}
        </aside>
      </div>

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
          onCloseRef.current();
        }}
      />
    </>,
    document.body,
  );
}
