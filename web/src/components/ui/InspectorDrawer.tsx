import { X } from 'lucide-react';
import { useEffect, useRef, type ReactNode } from 'react';

interface InspectorDrawerProps {
  open: boolean;
  title: string;
  subtitle?: string;
  onClose: () => void;
  footer?: ReactNode;
  children: ReactNode;
}

export function InspectorDrawer({
  open,
  title,
  subtitle,
  onClose,
  footer,
  children,
}: InspectorDrawerProps) {
  const prevFocusRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    if (!open) return;
    prevFocusRef.current = document.activeElement as HTMLElement | null;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('keydown', onKeyDown);
      prevFocusRef.current?.focus?.();
    };
  }, [open, onClose]);

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex justify-end">
      <div
        className="fixed inset-0 bg-scrim backdrop-blur-[1px]"
        onClick={onClose}
        aria-hidden="true"
      />
      <aside
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className="inspector-drawer relative z-10 w-full max-w-[520px] h-full bg-canvas border-l border-line flex flex-col"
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
            onClick={onClose}
            aria-label="关闭抽屉"
            className="w-8 h-8 rounded-sm grid place-items-center text-ink-2 hover:bg-well cursor-pointer border-0 bg-transparent"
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
  );
}
