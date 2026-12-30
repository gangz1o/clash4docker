import { Cpu, Loader2 } from 'lucide-react';
import { useRef, useState } from 'react';
import { MihomoCorePopover } from '@/components/shell/MihomoCorePopover';
import { Badge } from '@/components/ui/Badge';
import { Popover } from '@/components/ui/Popover';
import { Tooltip } from '@/components/ui/Tooltip';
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
  const { overview, activeBackendId, mihomoConfig } = useAppSession();
  const { info, checking, upgrading, error, checkUpdate } = useCoreUpdate();
  const [open, setOpen] = useState(false);
  const wrapRef = useRef<HTMLDivElement>(null);

  if (!overview) return null;

  const isLocal = activeBackendId === 'local';
  const remoteBackend = isLocal
    ? null
    : overview.remoteBackends.find((b) => b.id === activeBackendId) ?? null;

  const running = isLocal ? overview.mihomo.running : Boolean(mihomoConfig);
  const version = isLocal
    ? overview.mihomo.version || info?.currentVersion || ''
    : remoteBackend?.name || '远端实例';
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
  const tip = !isLocal
    ? `${remoteBackend?.name || '远端'} · ${running ? '在线' : '离线'}`
    : hasUpdate
      ? `Mihomo ${version || ''} · 可更新 ${info?.latestVersion}`
      : running
        ? `Mihomo ${version || '运行中'}`
        : `Mihomo ${version || ''} 已停止`;

  return (
    <div ref={wrapRef} className={variant === 'rail' ? 'relative w-full' : 'relative'}>
      {variant === 'rail' ? (
        <Tooltip content={tip} side="right" disabled={open}>
          <button
            type="button"
            onClick={handleToggle}
            aria-label={tip}
            aria-expanded={open}
            className={`rail-btn rail-control-btn ${stateClass}`}
          >
            <span className="rail-icon-wrap">
              {upgrading ? (
                <Loader2 className="w-[17px] h-[17px] animate-spin" />
              ) : (
                <Cpu className="w-[17px] h-[17px]" />
              )}
              <span className={`rail-icon-dot ${dotClass}`} aria-hidden="true" />
            </span>

            <span className="rail-label flex-1 text-left truncate" aria-hidden={!railExpanded}>
              {isLocal ? '内核' : '远端'}
            </span>

            <span className="rail-trailing inline-flex items-center" aria-hidden={!railExpanded}>
              {checking || upgrading ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin text-quiet" />
              ) : (
                <span className={`status-dot ${dotClass}`} />
              )}
            </span>
          </button>
        </Tooltip>
      ) : (
        <Badge
          tone={badgeTone}
          dot={hasUpdate}
          tooltip={tip}
          ariaExpanded={open}
          onClick={handleToggle}
          className="mono max-w-[120px] sm:max-w-none"
        >
          {upgrading ? <Loader2 className="w-3 h-3 animate-spin" /> : null}
          <span className="truncate">
            {isLocal ? version || (running ? '内核' : '已停止') : running ? '远端在线' : '远端离线'}
          </span>
        </Badge>
      )}

      <Popover
        open={open}
        anchorRef={wrapRef}
        placement={variant === 'rail' ? 'rail' : 'bottom-left'}
        mobileTitle={isLocal ? 'Mihomo 内核状态与更新' : remoteBackend?.name || '远端 Mihomo 状态'}
        ariaLabel="Mihomo 内核状态与更新"
        width={332}
        onClose={() => setOpen(false)}
      >
        <MihomoCorePopover
          running={running}
          pid={isLocal ? overview.mihomo.pid : undefined}
          currentVersion={version}
          isLocal={isLocal}
          remoteBackend={remoteBackend}
          remoteConfig={mihomoConfig}
          onClose={() => setOpen(false)}
          onOpenMaintenance={onOpenMaintenance}
        />
      </Popover>
    </div>
  );
}
