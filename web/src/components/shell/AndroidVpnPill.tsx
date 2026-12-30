import { Loader2 } from 'lucide-react';
import {
  isAndroidApp,
  toggleAndroidVpn,
  useAndroidVpn,
} from '@/lib/androidBridge';
import { cn } from '@/lib/cn';

export function AndroidVpnPill() {
  const status = useAndroidVpn((s) => s.status);
  if (!isAndroidApp()) return null;

  const isRunning = status === 'running';
  const isStarting = status === 'starting';
  const isError = status === 'error';

  const handleToggle = () => {
    if (isStarting) return;
    toggleAndroidVpn();
  };

  return (
    <button
      type="button"
      role="switch"
      aria-checked={isRunning}
      aria-label="系统 VPN 开关"
      disabled={isStarting}
      onClick={handleToggle}
      className={cn(
        'relative inline-flex items-center w-11 h-6 p-0.5 rounded-pill transition-[background-color,transform] duration-200 active:scale-95 cursor-pointer shrink-0 select-none focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand',
        isRunning
          ? 'bg-brand'
          : isStarting
            ? 'bg-st-warn-dot animate-pulse'
            : isError
              ? 'bg-st-err-dot'
              : 'bg-faint hover:bg-well-hover',
      )}
    >
      <span
        className={cn(
          'inline-flex items-center justify-center w-5 h-5 rounded-pill bg-switch-thumb shadow-thumb transition-transform duration-200',
          isRunning ? 'translate-x-5' : isStarting ? 'translate-x-2.5' : 'translate-x-0',
        )}
      >
        {isStarting ? (
          <Loader2 className="w-3 h-3 animate-spin text-st-warn-tx" aria-hidden="true" />
        ) : null}
      </span>
    </button>
  );
}
