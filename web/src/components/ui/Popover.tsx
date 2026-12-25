import { X } from 'lucide-react';
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from 'react';
import { createPortal } from 'react-dom';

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
  const panelRef = useRef<HTMLDivElement | null>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  const [isMobile, setIsMobile] = useState(() => window.innerWidth < 640);
  const [coords, setCoords] = useState<{ left: number; top?: number; bottom?: number }>({
    left: 12,
    top: 64,
  });

  const resolvedPlacement =
    placement ?? (align === 'right' ? 'bottom-right' : 'bottom-left');

  useEffect(() => {
    const onResize = () => setIsMobile(window.innerWidth < 640);
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  useLayoutEffect(() => {
    if (!open || isMobile) return;

    const updatePosition = () => {
      const anchor = anchorRef.current;
      if (!anchor) return;
      const rect = anchor.getBoundingClientRect();
      const vw = window.innerWidth;
      const vh = window.innerHeight;
      const panelW = panelRef.current?.offsetWidth || Math.min(width, vw - 24);
      const margin = 12;

      if (resolvedPlacement === 'rail') {
        const left = Math.min(rect.right + 14, vw - panelW - margin);
        const bottom = Math.max(margin, vh - rect.bottom - 4);
        setCoords({ left: Math.max(margin, left), bottom });
        return;
      }

      const rawLeft =
        resolvedPlacement === 'bottom-right' ? rect.right - panelW : rect.left;
      const left = Math.max(margin, Math.min(rawLeft, vw - panelW - margin));
      const spaceBelow = vh - rect.bottom - margin;
      const spaceAbove = rect.top - margin;

      if (spaceBelow < 200 && spaceAbove > spaceBelow) {
        setCoords({ left, bottom: Math.max(margin, vh - rect.top + 8) });
      } else {
        setCoords({ left, top: Math.max(margin, Math.min(rect.bottom + 8, vh - 120)) });
      }
    };

    updatePosition();
    const raf = window.requestAnimationFrame(updatePosition);
    window.addEventListener('resize', updatePosition);
    window.addEventListener('scroll', updatePosition, true);
    return () => {
      window.cancelAnimationFrame(raf);
      window.removeEventListener('resize', updatePosition);
      window.removeEventListener('scroll', updatePosition, true);
    };
  }, [open, isMobile, anchorRef, resolvedPlacement, width]);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: MouseEvent) => {
      const target = e.target as HTMLElement | null;
      if (!target) return;
      if (panelRef.current?.contains(target)) return;
      if (anchorRef.current?.contains(target)) return;
      if (target.closest?.('.ui-select-menu')) return;
      onCloseRef.current();
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.defaultPrevented) return;
      if (e.key === 'Escape') {
        e.preventDefault();
        onCloseRef.current();
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [open, anchorRef]);

  if (!open) return null;

  const label = ariaLabel || mobileTitle || '弹出面板';

  if (isMobile) {
    return createPortal(
      <div className="fixed inset-0 z-50 flex items-end justify-center">
        <div
          className="overlay-scrim fixed inset-0"
          onClick={() => onCloseRef.current()}
          aria-hidden="true"
        />
        <div
          ref={panelRef}
          role="dialog"
          aria-modal="true"
          aria-label={label}
          className="surface-sheet relative z-10 w-full max-h-[82dvh] overflow-y-auto p-4 pb-[calc(1rem+env(safe-area-inset-bottom,0px))]"
        >
          <div className="w-10 h-1 rounded-full bg-faint mx-auto mb-3" aria-hidden="true" />
          {mobileTitle ? (
            <div className="flex items-center justify-between gap-2 pb-3 mb-3 border-b border-line">
              <span className="text-sm font-semibold text-ink truncate">{mobileTitle}</span>
              <button
                type="button"
                onClick={() => onCloseRef.current()}
                aria-label="关闭弹窗"
                className="w-7 h-7 rounded-full grid place-items-center bg-transparent hover:bg-well text-ink-2 hover:text-ink border-0 cursor-pointer transition-colors"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
          ) : null}
          {children}
        </div>
      </div>,
      document.body,
    );
  }

  return createPortal(
    <div
      ref={panelRef}
      role="dialog"
      aria-label={label}
      style={{
        position: 'fixed',
        left: `${coords.left}px`,
        top: coords.top !== undefined ? `${coords.top}px` : undefined,
        bottom: coords.bottom !== undefined ? `${coords.bottom}px` : undefined,
        width: widthClass ? undefined : `${Math.min(width, window.innerWidth - 24)}px`,
      }}
      className={`z-50 surface-popover p-3.5 max-h-[calc(100dvh-24px)] max-w-[calc(100vw-24px)] overflow-y-auto ${widthClass ?? ''}`}
    >
      {children}
    </div>,
    document.body,
  );
}
