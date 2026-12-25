import { Cpu, Loader2 } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { MihomoCorePopover } from '@/components/shell/MihomoCorePopover';
import { Badge } from '@/components/ui/Badge';
import { useAppSession } from '@/context/AppSessionContext';
import { useCoreUpdate } from '@/context/CoreUpdateContext';

interface MihomoCoreControlProps {
  variant?: 'rail' | 'topbar';
  railExpanded?: boolean;
  onOpenMaintenance?: () => void;
}

export function MihomoCoreControl({
  variant = 'rail',
  railExpanded = false,
  onOpenMaintenance,
}: MihomoCoreControlProps) {
  const { overview, activeBackendId } = useAppSession();
  const { info, checking, upgrading, error, checkUpdate } = useCoreUpdate();
  const [open, setOpen] = useState(false);
  const wrapRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', onPointerDown);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  if (!overview) return null;

  const isLocal = activeBackendId === 'local';
  const running = overview.mihomo.running;
  const version = overview.mihomo.version || info?.currentVersion || '';
  const hasUpdate = isLocal && Boolean(info?.updateAvailable);

  const handleToggle = () => {
    const next = !open;
    setOpen(next);
    if (next && isLocal && !info && !checking && !error) {
      void checkUpdate({ force: false, silent: true });
    }
  };

  const stateClass = hasUpdate ? 'is-update' : running ? 'is-on' : 'is-err';
  const dotClass = hasUpdate ? 'is-info' : running ? 'is-ok' : 'is-err';
  const badgeTone = hasUpdate ? 'info' : running ? 'ok' : 'err';
  const tip = hasUpdate
    ? `Mihomo ${version || '内核'} · 有新版本 ${info?.latestVersion} 可更新`
    : running
      ? `Mihomo ${version || '运行中'} · 点击检测更新`
      : `Mihomo ${version || ''} 未运行 · 点击查看`;

  const popoverPosClass =
    variant === 'rail'
      ? 'rail-popover w-[332px] max-w-[calc(100vw-88px)]'
      : 'absolute left-0 mt-2 w-[320px] max-w-[calc(100vw-24px)] z-40';

  return (
    <div ref={wrapRef} className={variant === 'rail' ? 'relative w-full' : 'relative'}>
      {variant === 'rail' ? (
        <button
          type="button"
          onClick={handleToggle}
          title={railExpanded ? undefined : tip}
          aria-label={tip}
          aria-expanded={open}
          className={`rail-btn rail-control-btn rail-core-btn ${stateClass}`}
        >
          <span className="rail-icon-wrap">
            {upgrading ? (
              <Loader2 className="w-[18px] h-[18px] animate-spin" />
            ) : (
              <Cpu className="w-[18px] h-[18px]" />
            )}
            <span className={`rail-icon-dot ${dotClass}`} aria-hidden="true" />
          </span>

          <span
            className="rail-label flex-1 min-w-0 flex flex-col items-start text-left"
            aria-hidden={!railExpanded}
          >
            <span className="text-2xs font-medium text-quiet leading-tight inline-flex items-center gap-1.5">
              <span>Mihomo</span>
              {!running ? <span className="text-st-err-tx">未运行</span> : null}
            </span>
            <span className="text-xs font-semibold mono text-ink leading-tight mt-0.5 truncate max-w-full">
              {version || (running ? '运行中' : '已停止')}
            </span>
          </span>

          <span className="rail-trailing inline-flex items-center" aria-hidden={!railExpanded}>
            {checking || upgrading ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin text-quiet" />
            ) : hasUpdate ? (
              <Badge tone="info" size="xs">
                更新
              </Badge>
            ) : (
              <span className={`status-dot ${running ? 'is-ok' : 'is-err'}`} />
            )}
          </span>
        </button>
      ) : (
        <Badge
          tone={badgeTone}
          dot={hasUpdate}
          title={tip}
          ariaExpanded={open}
          onClick={handleToggle}
          className="mono"
        >
          {upgrading ? <Loader2 className="w-3 h-3 animate-spin" /> : null}
          <span>{version || (running ? 'Mihomo' : '内核未运行')}</span>
        </Badge>
      )}

      {open ? (
        <MihomoCorePopover
          running={running}
          pid={overview.mihomo.pid}
          currentVersion={version}
          isLocal={isLocal}
          positionClass={popoverPosClass}
          onClose={() => setOpen(false)}
          onOpenMaintenance={onOpenMaintenance}
        />
      ) : null}
    </div>
  );
}
