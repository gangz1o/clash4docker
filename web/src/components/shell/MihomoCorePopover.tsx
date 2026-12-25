import {
  ArrowUpCircle,
  Cpu,
  ExternalLink,
  Loader2,
  RefreshCw,
  Wrench,
} from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { useCoreUpdate } from '@/context/CoreUpdateContext';
import { formatBytes, formatRelativeTime } from '@/lib/format';
import type { BackendSummary } from '@/types/glash';
import type { MihomoConfig } from '@/types/mihomo';

interface MihomoCorePopoverProps {
  running: boolean;
  pid?: number;
  currentVersion: string;
  isLocal: boolean;
  remoteBackend?: BackendSummary | null;
  remoteConfig?: MihomoConfig | null;
  onClose: () => void;
  onOpenMaintenance?: () => void;
}

export function MihomoCorePopover({
  running,
  pid,
  currentVersion,
  isLocal,
  remoteBackend,
  remoteConfig,
  onClose,
  onOpenMaintenance,
}: MihomoCorePopoverProps) {
  const { info, checking, upgrading, error, checkUpdate, upgradeCore } = useCoreUpdate();

  const sourceLabel =
    info?.source === 'managed' ? '在线更新' : info?.source === 'bundled' ? '镜像内置' : null;
  const isSmart = isLocal && (info?.variant === 'smart' || currentVersion.toLowerCase().includes('smart'));

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink min-w-0">
          <Cpu className="w-4 h-4 text-brand-ink shrink-0" />
          <span className="truncate">
            {!isLocal ? remoteBackend?.name || '远端 Mihomo' : isSmart ? 'Mihomo Smart' : 'Mihomo 内核'}
          </span>
          {isSmart ? (
            <Badge variant="tag" tone="ai" size="xs">
              Smart
            </Badge>
          ) : null}
          {!isLocal ? (
            <Badge variant="pill" tone="info" size="xs">
              远端模式
            </Badge>
          ) : null}
          {isLocal && running && pid ? (
            <span className="text-2xs font-normal text-quiet mono">PID {pid}</span>
          ) : null}
        </div>
        <Badge tone={running ? 'ok' : 'err'} dot>
          {!isLocal ? (running ? '已连通' : '未连通') : running ? '运行中' : '未运行'}
        </Badge>
      </div>

      {!isLocal ? (
        <div className="space-y-2.5">
          <div className="rounded-card bg-well p-3 space-y-2 text-xs">
            <div className="flex items-center justify-between gap-2">
              <span className="text-ink-2">接口地址</span>
              <span className="mono text-ink truncate max-w-[190px]">
                {remoteBackend?.url || '--'}
              </span>
            </div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-ink-2">运行模式</span>
              <span className="mono font-medium text-ink">
                {remoteConfig?.mode || '--'}
              </span>
            </div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-ink-2">监听端口</span>
              <span className="mono text-ink">
                {remoteConfig
                  ? `Mixed ${remoteConfig['mixed-port'] || '-'} / HTTP ${remoteConfig.port || '-'}`
                  : '--'}
              </span>
            </div>
          </div>
          <div className="rounded-sm bg-well p-2.5 text-xs text-ink-2 leading-relaxed">
            当前正在管理远端 Mihomo 实例。切换回「本机 Mihomo」后可在线检测与更新本机内核。
          </div>
        </div>
      ) : (
        <>
          <div className="rounded-card bg-well p-3 space-y-2 text-xs">
            <div className="flex items-center justify-between gap-2">
              <span className="text-ink-2">当前版本</span>
              <span className="inline-flex items-center gap-1.5 min-w-0">
                <span className="mono font-semibold text-ink truncate">
                  {currentVersion || '未检测到'}
                </span>
                {sourceLabel ? (
                  <Badge variant="tag" size="xs" tone="mute">
                    {sourceLabel}
                  </Badge>
                ) : null}
              </span>
            </div>

            <div className="flex items-center justify-between gap-2">
              <span className="text-ink-2">最新版本</span>
              {checking && !info ? (
                <span className="inline-flex items-center gap-1 text-quiet">
                  <Loader2 className="w-3 h-3 animate-spin" />
                  检测中...
                </span>
              ) : info?.latestVersion ? (
                <span className="inline-flex items-center gap-1.5">
                  <span className="mono font-semibold text-ink">{info.latestVersion}</span>
                  <Badge tone={info.updateAvailable ? 'info' : 'ok'}>
                    {info.updateAvailable ? '可更新' : '已是最新'}
                  </Badge>
                </span>
              ) : (
                <span className="text-quiet">--</span>
              )}
            </div>

            {info?.platform ? (
              <div className="flex items-center justify-between gap-2 text-2xs text-quiet pt-1 border-t border-line">
                <span className="mono">
                  {info.platform}
                  {info.assetSize ? ` · ${formatBytes(info.assetSize)}` : ''}
                </span>
                <span className="inline-flex items-center gap-2">
                  {info.publishedAt ? <span>{formatRelativeTime(info.publishedAt)}</span> : null}
                  {info.releaseUrl ? (
                    <a
                      href={info.releaseUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-0.5 text-brand-ink hover:underline no-underline"
                    >
                      日志
                      <ExternalLink className="w-3 h-3" />
                    </a>
                  ) : null}
                </span>
              </div>
            ) : null}
          </div>

          {error ? (
            <div className="rounded-sm px-2.5 py-2 text-xs bg-st-err-bg text-st-err-tx border border-st-err-bd leading-relaxed">
              {error}
            </div>
          ) : null}

          {info?.updateAvailable && !info.canUpgrade && info.upgradeBlocked ? (
            <div className="rounded-sm px-2.5 py-2 text-xs bg-st-warn-bg text-st-warn-tx border border-st-warn-bd leading-relaxed">
              {info.upgradeBlocked}
            </div>
          ) : null}

          <div className="flex items-center justify-between gap-2 pt-0.5">
            <div className="flex items-center gap-1.5">
              {info?.updateAvailable && info.canUpgrade ? (
                <Button
                  size="sm"
                  variant="primary"
                  disabled={upgrading || checking}
                  onClick={() => void upgradeCore()}
                >
                  {upgrading ? (
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                  ) : (
                    <ArrowUpCircle className="w-3.5 h-3.5" />
                  )}
                  {upgrading ? '更新中...' : '在线更新'}
                </Button>
              ) : null}

              <Button
                size="sm"
                variant="secondary"
                disabled={checking || upgrading}
                onClick={() => void checkUpdate({ force: true })}
              >
                <RefreshCw className={`w-3.5 h-3.5 ${checking ? 'animate-spin' : ''}`} />
                {checking ? '检测中' : '检测更新'}
              </Button>
            </div>

            {onOpenMaintenance ? (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  onClose();
                  onOpenMaintenance();
                }}
              >
                <Wrench className="w-3.5 h-3.5" />
                维护
              </Button>
            ) : null}
          </div>
        </>
      )}
    </div>
  );
}
