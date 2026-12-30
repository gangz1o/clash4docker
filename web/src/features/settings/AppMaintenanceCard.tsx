import {
  AlertTriangle,
  ArrowUpCircle,
  Check,
  Copy,
  ExternalLink,
  Loader2,
  RefreshCw,
} from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { useAppSession } from '@/context/AppSessionContext';
import { useAppUpdate } from '@/context/AppUpdateContext';
import { useToast } from '@/context/ToastContext';
import { AutoUpdateSettingsSection } from '@/features/settings/AutoUpdateSettingsSection';
import { resolveAppUpdateUiMeta } from '@/features/settings/appUpdateMeta';
import { useCopyFeedback } from '@/hooks/useCopyFeedback';
import { formatBytes, formatRelativeTime, hasValidTimestamp } from '@/lib/format';
import type { Settings } from '@/types/glash';

interface AppMaintenanceCardProps {
  settings: Settings;
  savedWatchtowerUrl?: string;
  readOnly: boolean;
  onChange: (next: Settings) => void;
}

export function AppMaintenanceCard({
  settings,
  savedWatchtowerUrl = '',
  readOnly,
  onChange,
}: AppMaintenanceCardProps) {
  const { overview } = useAppSession();
  const {
    info,
    checking,
    upgrading,
    restarting,
    error,
    checkUpdate,
    upgradeApp,
    triggerWatchtower,
  } = useAppUpdate();
  const { push } = useToast();
  const [confirmAction, setConfirmAction] = useState<'self' | 'watchtower' | null>(null);
  const { copied: copiedCmd, copy } = useCopyFeedback(1800);

  const meta = resolveAppUpdateUiMeta(info);
  const currentVersion =
    info?.currentVersion || (overview?.version ? `v${overview.version}` : '未检测到');
  const bundledVersion = info?.bundledVersion || currentVersion;
  const dockerCmd = 'docker compose pull && docker compose up -d';
  const busy = checking || upgrading || restarting;

  const handleCopyCmd = async () => {
    if (await copy(dockerCmd)) {
      push('ok', '升级命令已复制');
    } else {
      push('err', '复制失败');
    }
  };

  return (
    <Card>
      <CardHeader
        title="glash 版本更新"
        description={hasValidTimestamp(info?.checkedAt) ? `上次检测：${formatRelativeTime(info?.checkedAt)}` : undefined}
        actions={
          <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap">
            <Button
              size="sm"
              variant="secondary"
              className="shrink-0"
              disabled={busy}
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
                disabled={busy}
                onClick={() => setConfirmAction('self')}
              >
                {upgrading || restarting ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <ArrowUpCircle className="w-3.5 h-3.5" />
                )}
                {restarting
                  ? '重启中...'
                  : upgrading
                    ? '下载中...'
                    : meta.upgradeButtonLabel}
              </Button>
            ) : null}
          </div>
        }
      />

      {restarting ? (
        <div className="mb-3 rounded-card px-3.5 py-2.5 text-xs bg-st-info-bg text-st-info-tx flex items-center gap-2">
          <Loader2 className="w-4 h-4 animate-spin shrink-0" />
          <span>正在平滑重启，就绪后自动刷新...</span>
        </div>
      ) : null}

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 text-sm">
        <div className="rounded-card bg-well px-3.5 py-3 space-y-1">
          <div className="text-xs text-quiet">当前版本</div>
          <div className="flex items-center gap-2 flex-nowrap min-w-0">
            <span className="mono font-semibold text-ink truncate">{currentVersion}</span>
            <Badge variant="tag" size="xs" tone={info?.source === 'managed' ? 'info' : 'mute'} className="whitespace-nowrap shrink-0">
              {meta.sourceLabel}
            </Badge>
          </div>
          {info?.source === 'managed' && bundledVersion && bundledVersion !== currentVersion ? (
            <div className="text-2xs text-quiet mono">基础镜像：{bundledVersion}</div>
          ) : null}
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

        <div className="rounded-card bg-well px-3.5 py-3 space-y-1 min-w-0">
          <div className="text-xs text-quiet">{meta.platformCardTitle}</div>
          <div className="flex items-center gap-2 flex-nowrap min-w-0">
            <span className="mono font-medium text-ink whitespace-nowrap shrink-0">{info?.platform || '--'}</span>
            <span className="text-2xs mono text-ink-2 truncate min-w-0">{meta.platformSubtitle}</span>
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

      {info?.requiresImageRebuild && info.updateAvailable ? (
        <div className="mt-3 rounded-card px-3.5 py-2.5 text-xs bg-st-warn-bg text-st-warn-tx flex items-start gap-2">
          <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />
          <span>包含基础镜像变更，建议重建 Docker 容器。</span>
        </div>
      ) : null}

      {error ? (
        <div className="mt-3 rounded-card px-3.5 py-2.5 text-xs bg-st-err-bg text-st-err-tx">
          {error}
        </div>
      ) : null}

      {info?.updateAvailable && !info.canUpgrade && info.upgradeBlocked ? (
        <div className="mt-3 rounded-card px-3.5 py-2.5 text-xs bg-st-warn-bg text-st-warn-tx space-y-2">
          <div>{info.upgradeBlocked}</div>
          {meta.showDockerCmd ? (
            <div className="flex items-center justify-between gap-2 rounded-md bg-card/85 px-3 py-1.5 min-w-0">
              <code className="mono text-xs text-ink truncate min-w-0 flex-1">{dockerCmd}</code>
              <Button size="xs" variant="ghost" className="shrink-0" onClick={() => void handleCopyCmd()}>
                {copiedCmd ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
                {copiedCmd ? '已复制' : '复制'}
              </Button>
            </div>
          ) : info.releaseUrl ? (
            <div>
              <a
                href={info.releaseUrl}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 text-brand-ink hover:underline no-underline font-medium"
              >
                前往 GitHub Release 下载安装包
                <ExternalLink className="w-3.5 h-3.5" />
              </a>
            </div>
          ) : null}
        </div>
      ) : null}

      <AutoUpdateSettingsSection
        settings={settings}
        readOnly={readOnly}
        watchtowerSaved={Boolean(savedWatchtowerUrl.trim() || info?.watchtowerConfigured)}
        busy={busy}
        clientMode={meta.clientMode}
        onChange={onChange}
        onTriggerWatchtower={() => setConfirmAction('watchtower')}
      />

      <ConfirmDialog
        open={confirmAction !== null}
        title={
          confirmAction === 'watchtower'
            ? '触发 Watchtower 重建镜像？'
            : meta.confirmTitle
        }
        description={
          confirmAction === 'watchtower'
            ? '将拉取最新镜像并重建容器，服务短暂中断。'
            : meta.confirmDescription
        }
        confirmText={confirmAction === 'watchtower' ? '触发重建' : meta.confirmButtonLabel}
        tone="warn"
        busy={upgrading}
        onCancel={() => setConfirmAction(null)}
        onConfirm={() => {
          const action = confirmAction;
          setConfirmAction(null);
          if (action === 'watchtower') {
            void triggerWatchtower();
          } else if (action === 'self') {
            void upgradeApp();
          }
        }}
      />
    </Card>
  );
}
