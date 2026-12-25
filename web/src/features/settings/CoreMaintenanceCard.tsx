import { ArrowUpCircle, ExternalLink, Loader2, RefreshCw } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { useAppSession } from '@/context/AppSessionContext';
import { useCoreUpdate } from '@/context/CoreUpdateContext';
import { formatBytes, formatRelativeTime } from '@/lib/format';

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
    info?.source === 'managed' ? '持久化在线更新' : info?.source === 'bundled' ? '镜像内置' : '--';

  return (
    <Card>
      <CardHeader
        title={isSmart ? 'Mihomo Smart 内核版本' : 'Mihomo 内核版本'}
        description={
          info?.checkedAt
            ? `上次检测：${formatRelativeTime(info.checkedAt)} · 在线更新会先执行 SHA256 校验与配置试跑，失败自动回滚`
            : isSmart
              ? '在线检测 vernesong/mihomo Smart 预发布内核，并配套 LightGBM Model.bin'
              : '在线检测 MetaCubeX/mihomo 官方 Release，并支持一键下载校验与无缝切换'
        }
        actions={
          <div className="flex items-center gap-2 flex-wrap">
            <Button
              size="sm"
              variant="secondary"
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
                disabled={upgrading || checking}
                onClick={() => void upgradeCore()}
              >
                {upgrading ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <ArrowUpCircle className="w-3.5 h-3.5" />
                )}
                {upgrading ? '更新并重启中...' : `更新到 ${info.latestVersion}`}
              </Button>
            ) : null}
          </div>
        }
      />

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 text-sm">
        <div className="rounded-card bg-well p-3 space-y-1">
          <div className="text-xs text-quiet">当前版本</div>
          <div className="flex items-center gap-2 flex-wrap">
            <span className="mono font-semibold text-ink">{currentVersion}</span>
            {isSmart ? <Badge variant="tag" size="xs" tone="ai">Smart</Badge> : null}
            <Badge tone={running ? 'ok' : 'err'} dot>{running ? '运行中' : '未运行'}</Badge>
          </div>
        </div>

        <div className="rounded-card bg-well p-3 space-y-1">
          <div className="text-xs text-quiet">{isSmart ? 'Smart 最新版本' : '官方最新版本'}</div>
          <div className="flex items-center gap-2 flex-wrap">
            <span className="mono font-semibold text-ink">
              {info?.latestVersion || (checking ? '检测中...' : '--')}
            </span>
            {info?.latestVersion ? (
              <Badge tone={info.updateAvailable ? 'info' : 'ok'}>
                {info.updateAvailable ? '可更新' : '已是最新'}
              </Badge>
            ) : null}
          </div>
        </div>

        <div className="rounded-card bg-well p-3 space-y-1">
          <div className="text-xs text-quiet">运行平台与来源</div>
          <div className="flex items-center gap-2 flex-wrap">
            <span className="mono font-medium text-ink">{info?.platform || '--'}</span>
            <span className="text-xs text-ink-2">{sourceLabel}</span>
            {isSmart ? (
              <Badge tone={modelReady ? 'ok' : 'warn'} size="xs">
                {modelReady ? 'Model.bin 就绪' : '缺少 Model.bin'}
              </Badge>
            ) : null}
          </div>
        </div>
      </div>

      {info?.releaseUrl || info?.assetSize ? (
        <div className="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-quiet">
          <span className="mono">
            {info.assetName || ''}
            {info.assetSize ? ` (${formatBytes(info.assetSize)})` : ''}
            {info.publishedAt ? ` · 发布于 ${formatRelativeTime(info.publishedAt)}` : ''}
          </span>
          {info.releaseUrl ? (
            <a
              href={info.releaseUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-brand-ink hover:underline no-underline font-medium"
            >
              查看 GitHub Release
              <ExternalLink className="w-3.5 h-3.5" />
            </a>
          ) : null}
        </div>
      ) : null}

      {error ? (
        <div className="mt-3 rounded-sm px-3 py-2 text-xs bg-st-err-bg text-st-err-tx border border-st-err-bd">
          {error}
        </div>
      ) : null}

      {info?.updateAvailable && !info.canUpgrade && info.upgradeBlocked ? (
        <div className="mt-3 rounded-sm px-3 py-2 text-xs bg-st-warn-bg text-st-warn-tx border border-st-warn-bd">
          {info.upgradeBlocked}
        </div>
      ) : null}
    </Card>
  );
}
