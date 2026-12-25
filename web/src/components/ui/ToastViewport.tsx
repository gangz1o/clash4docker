import { AlertCircle, CheckCircle2, Info, X } from 'lucide-react';
import { useToast, type ToastTone } from '@/context/ToastContext';

const TONE_CLASS: Record<ToastTone, string> = {
  ok: 'bg-st-ok-bg text-st-ok-tx border-st-ok-bd',
  err: 'bg-st-err-bg text-st-err-tx border-st-err-bd',
  warn: 'bg-st-warn-bg text-st-warn-tx border-st-warn-bd',
  info: 'bg-st-info-bg text-st-info-tx border-st-info-bd',
};

export function ToastViewport() {
  const { items, dismiss } = useToast();
  if (items.length === 0) return null;

  return (
    <div className="fixed right-4 bottom-20 lg:bottom-4 z-50 flex flex-col gap-2 max-w-sm w-[calc(100vw-2rem)]">
      {items.map((item) => (
        <div
          key={item.id}
          className="surface-card shadow-popover border-line-strong px-3.5 py-2.5 flex items-center gap-2.5 text-sm"
        >
          <span
            className={`w-6 h-6 rounded-full border grid place-items-center shrink-0 ${TONE_CLASS[item.tone]}`}
          >
            {item.tone === 'ok' ? (
              <CheckCircle2 className="w-3.5 h-3.5" />
            ) : item.tone === 'err' || item.tone === 'warn' ? (
              <AlertCircle className="w-3.5 h-3.5" />
            ) : (
              <Info className="w-3.5 h-3.5" />
            )}
          </span>
          <span className="flex-1 text-ink break-words">{item.message}</span>
          <button
            type="button"
            onClick={() => dismiss(item.id)}
            aria-label="关闭通知"
            className="text-quiet hover:text-ink bg-transparent border-0 cursor-pointer p-0.5"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      ))}
    </div>
  );
}
