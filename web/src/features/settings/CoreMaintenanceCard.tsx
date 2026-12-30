import { ArrowUpCircle, ExternalLink, Loader2, RefreshCw } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { useAppSession } from '@/context/AppSessionContext';
import { useCoreUpdate } from '@/context/CoreUpdateContext';
import { formatBytes, formatRelativeTime, hasValidTimestamp } from '@/lib/format';

interface CoreMaintenanceCardProps {
  readOnly: boolean;
}

export function CoreMaintenanceCard({ readOnly }: CoreMaintenanceCardProps) {
  const { overview } = useAppSession();
  const { info, checking, upgrading, error, checkUpdate, upgradeCore } = useCoreUpdate();

  const currentVersion = overview?.mihomo.version || info?.currentVersion || '未检测到';
  const running = Boolean(overview?.mihomo.running);
  const isSmart = (info?.variant || overview?.mihomo.variant) === 'smart';
  const modelReady = Boolean(info?.smartModelInstalled ?? overview?.diagnostics.geodata.smartModel);
  const sourceLabel =
    info?.source === 'managed' ? '在线更新' : info?.source === 'bundled' ? '镜像内置' : '--';

  return (
    <Card>
      <CardHeader
        title={isSmart ? 'Mihomo Smart 内核' : 'Mihomo 内核'}
        description={hasValidTimestamp(info?.checkedAt) ? `上次检测：${formatRelativeTime(info?.checkedAt)}` : undefined}
        actions={
          <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap">
            <Button
              size="sm"
              variant="secondary"
              className="shrink-0"
              disabled={checking || upgrading}
              onClick={() => void checkUpdate({ force: true })}
            >
              <RefreshCw className={`w-3.5 h-3.5 ${checking ? 'animate-spin' : ''}`} />
              {checking ? '检测中...' : '检测更新'}
            </Button>
            {!readOnly && info?.updateAvailable && info.canUpgrade ? (
              <Button
                size="sm"
                variant="primary"
                className="shrink-0"
                disabled={upgrading || checking}
                onClick={() => void upgradeCore()}
              >
                {upgrading ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <ArrowUpCircle className="w-3.5 h-3.5" />
                )}
                {upgrading ? '更新中...' : `更新到 ${info.latestVersion}`}
              </Button>
            ) : null}
          </div>
        }
      />

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 text-sm">
        <div className="rounded-card bg-well px-3.5 py-3 space-y-1">
          <div className="text-xs text-quiet">当前版本</div>
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
            <span className="mono font-semibold text-ink whitespace-nowrap shrink-0">{currentVersion}</span>
            {isSmart ? <Badge variant="tag" size="xs" tone="ai" className="whitespace-nowrap shrink-0">Smart</Badge> : null}
            <Badge tone={running ? 'ok' : 'err'} dot className="whitespace-nowrap shrink-0">{running ? '运行中' : '未运行'}</Badge>
          </div>
        </div>

        <div className="rounded-card bg-well px-3.5 py-3 space-y-1">
          <div className="text-xs text-quiet">最新版本</div>
          <div className="flex items-center gap-2 flex-nowrap min-w-0">
            <span className="mono font-semibold text-ink truncate">
              {info?.latestVersion || (checking ? '检测中...' : '--')}
            </span>
            {info?.latestVersion ? (
              <Badge tone={info.updateAvailable ? 'info' : 'ok'} className="whitespace-nowrap shrink-0">
                {info.updateAvailable ? '可更新' : '最新'}
              </Badge>
            ) : null}
          </div>
        </div>

        <div className="rounded-card bg-well px-3.5 py-3 space-y-1">
          <div className="text-xs text-quiet">平台与来源</div>
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
            <span className="mono font-medium text-ink whitespace-nowrap shrink-0">{info?.platform || '--'}</span>
            <span className="text-xs text-ink-2 whitespace-nowrap shrink-0">{sourceLabel}</span>
            {isSmart ? (
              <Badge tone={modelReady ? 'ok' : 'warn'} size="xs" className="whitespace-nowrap shrink-0">
                {modelReady ? 'Model.bin 就绪' : '缺少 Model.bin'}
              </Badge>
            ) : null}
          </div>
        </div>
      </div>

      {info?.releaseUrl || info?.assetSize ? (
        <div className="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-quiet">
          <span className="mono min-w-0 break-all sm:break-normal">
            {info.assetName || ''}
            {info.assetSize ? ` (${formatBytes(info.assetSize)})` : ''}
            {hasValidTimestamp(info.publishedAt) ? ` · ${formatRelativeTime(info.publishedAt)}` : ''}
          </span>
          {info.releaseUrl ? (
            <a
              href={info.releaseUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-brand-ink hover:underline no-underline font-medium"
            >
              GitHub Release
              <ExternalLink className="w-3.5 h-3.5" />
            </a>
          ) : null}
        </div>
      ) : null}

      {error ? (
        <div className="mt-3 rounded-card px-3.5 py-2.5 text-xs bg-st-err-bg text-st-err-tx">
          {error}
        </div>
      ) : null}

      {info?.updateAvailable && !info.canUpgrade && info.upgradeBlocked ? (
        <div className="mt-3 rounded-card px-3.5 py-2.5 text-xs bg-st-warn-bg text-st-warn-tx">
          {info.upgradeBlocked}
        </div>
      ) : null}
    </Card>
  );
}
