import { AlertTriangle, CheckCircle2, Info, X, XCircle } from 'lucide-react';
import { useToast, type ToastTone } from '@/context/ToastContext';

const TONE_CLASS: Record<ToastTone, string> = {
  ok: 'bg-st-ok-bg text-st-ok-tx border-st-ok-bd',
  err: 'bg-st-err-bg text-st-err-tx border-st-err-bd',
  warn: 'bg-st-warn-bg text-st-warn-tx border-st-warn-bd',
  info: 'bg-st-info-bg text-st-info-tx border-st-info-bd',
};

export function ToastViewport() {
  const { items, dismiss, pause, resume } = useToast();
  if (items.length === 0) return null;

  return (
    <div
      aria-live="polite"
      aria-atomic="false"
      className="fixed right-4 bottom-[calc(4.75rem+env(safe-area-inset-bottom))] lg:bottom-4 z-[80] flex flex-col gap-2 max-w-sm w-[calc(100vw-2rem)]"
    >
      {items.map((item) => (
        <div
          key={item.id}
          role={item.tone === 'err' ? 'alert' : 'status'}
          onMouseEnter={() => pause(item.id)}
          onMouseLeave={() => resume(item.id)}
          onFocus={() => pause(item.id)}
          onBlur={() => resume(item.id)}
          className={`ui-toast tone-${item.tone} px-3.5 py-2.5 flex items-center gap-2.5 text-sm`}
        >
          <span
            className={`w-6 h-6 rounded-full border grid place-items-center shrink-0 ${TONE_CLASS[item.tone]}`}
          >
            {item.tone === 'ok' ? (
              <CheckCircle2 className="w-3.5 h-3.5" />
            ) : item.tone === 'warn' ? (
              <AlertTriangle className="w-3.5 h-3.5" />
            ) : item.tone === 'err' ? (
              <XCircle className="w-3.5 h-3.5" />
            ) : (
              <Info className="w-3.5 h-3.5" />
            )}
          </span>
          <span className="flex-1 text-ink break-words leading-snug">{item.message}</span>
          <button
            type="button"
            onClick={() => dismiss(item.id)}
            aria-label="关闭通知"
            className="w-6 h-6 rounded-full grid place-items-center text-quiet hover:text-ink hover:bg-well bg-transparent border-0 cursor-pointer shrink-0 transition-colors"
          >
            <X className="w-3.5 h-3.5" />
          </button>
          <span
            aria-hidden="true"
            className="ui-toast-bar"
            style={{ animationDuration: `${item.durationMs}ms` }}
          />
        </div>
      ))}
    </div>
  );
}
