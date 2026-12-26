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
import { formatBytes, formatRelativeTime } from '@/lib/format';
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
  const [copiedCmd, setCopiedCmd] = useState(false);

  const currentVersion =
    info?.currentVersion || (overview?.version ? `v${overview.version}` : '未检测到');
  const bundledVersion = info?.bundledVersion || currentVersion;
  const sourceLabel =
    info?.source === 'managed'
      ? '持久化在线热更新'
      : info?.source === 'bundled'
        ? '镜像内置'
        : '--';
  const imageTag = info?.imageTag || 'gangz1o/glash:latest';
  const dockerCmd = 'docker compose pull && docker compose up -d';
  const busy = checking || upgrading || restarting;

  const handleCopyCmd = async () => {
    try {
      await navigator.clipboard.writeText(dockerCmd);
      setCopiedCmd(true);
      push('ok', '升级命令已复制到剪贴板');
      window.setTimeout(() => setCopiedCmd(false), 1800);
    } catch {
      push('err', '复制失败，请手动选中命令复制');
    }
  };

  return (
    <Card>
      <CardHeader
        title="glash 控制面与镜像更新"
        description={
          info?.checkedAt
            ? `上次检测：${formatRelativeTime(info.checkedAt)} · 支持 SHA256 校验、平滑原地切换与启动失败自动回滚`
            : '检测 gangz1o/clash4docker 最新 Release，支持免 docker.sock 原地自更新与定时自动升级'
        }
        actions={
          <div className="flex items-center gap-2 flex-wrap">
            <Button
              size="sm"
              variant="secondary"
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
                disabled={busy}
                onClick={() => setConfirmAction('self')}
              >
                {upgrading || restarting ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <ArrowUpCircle className="w-3.5 h-3.5" />
                )}
                {restarting
                  ? '切换重启中...'
                  : upgrading
                    ? '下载校验中...'
                    : `更新到 ${info.latestVersion}`}
              </Button>
            ) : null}
          </div>
        }
      />

      {restarting ? (
        <div className="mb-3 rounded-sm px-3 py-2.5 text-xs bg-st-info-bg text-st-info-tx border border-st-info-bd flex items-center gap-2">
          <Loader2 className="w-4 h-4 animate-spin shrink-0" />
          <span>控制面正在平滑切换并重启至新版本，就绪后页面将自动刷新（约 2 ~ 10 秒）...</span>
        </div>
      ) : null}

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 text-sm">
        <div className="rounded-card bg-well p-3 space-y-1">
          <div className="text-xs text-quiet">当前运行版本</div>
          <div className="flex items-center gap-2 flex-wrap">
            <span className="mono font-semibold text-ink">{currentVersion}</span>
            <Badge variant="tag" size="xs" tone={info?.source === 'managed' ? 'info' : 'mute'}>
              {sourceLabel}
            </Badge>
          </div>
          {info?.source === 'managed' && bundledVersion && bundledVersion !== currentVersion ? (
            <div className="text-2xs text-quiet mono">镜像基础版：{bundledVersion}</div>
          ) : null}
        </div>

        <div className="rounded-card bg-well p-3 space-y-1">
          <div className="text-xs text-quiet">官方最新版本</div>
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
          <div className="text-xs text-quiet">运行平台与镜像标签</div>
          <div className="flex items-center gap-2 flex-wrap">
            <span className="mono font-medium text-ink">{info?.platform || '--'}</span>
            <span className="text-2xs mono text-ink-2 truncate">{imageTag}</span>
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

      {info?.requiresImageRebuild && info.updateAvailable ? (
        <div className="mt-3 rounded-sm px-3 py-2 text-xs bg-st-warn-bg text-st-warn-tx border border-st-warn-bd flex items-start gap-2">
          <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />
          <span>该版本包含基础镜像层变更，建议通过 Watchtower 或手动拉取最新 Docker 镜像重建容器。</span>
        </div>
      ) : null}

      {error ? (
        <div className="mt-3 rounded-sm px-3 py-2 text-xs bg-st-err-bg text-st-err-tx border border-st-err-bd">
          {error}
        </div>
      ) : null}

      {info?.updateAvailable && !info.canUpgrade && info.upgradeBlocked ? (
        <div className="mt-3 rounded-sm px-3 py-2 text-xs bg-st-warn-bg text-st-warn-tx border border-st-warn-bd space-y-2">
          <div>{info.upgradeBlocked}</div>
          <div className="flex items-center justify-between gap-2 rounded-sm bg-canvas/70 px-2.5 py-1.5 border border-line">
            <code className="mono text-xs text-ink truncate">{dockerCmd}</code>
            <Button size="xs" variant="ghost" onClick={() => void handleCopyCmd()}>
              {copiedCmd ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
              {copiedCmd ? '已复制' : '复制'}
            </Button>
          </div>
        </div>
      ) : null}

      <AutoUpdateSettingsSection
        settings={settings}
        readOnly={readOnly}
        watchtowerSaved={Boolean(savedWatchtowerUrl.trim() || info?.watchtowerConfigured)}
        busy={busy}
        onChange={onChange}
        onTriggerWatchtower={() => setConfirmAction('watchtower')}
      />

      <ConfirmDialog
        open={confirmAction !== null}
        title={confirmAction === 'watchtower' ? '触发 Watchtower 重建容器镜像？' : `在线更新 glash 到 ${info?.latestVersion ?? ''}？`}
        description={
          confirmAction === 'watchtower'
            ? '将向已配置的 Watchtower 发送更新指令，拉取最新镜像并重建容器，期间代理与控制台会短暂中断。'
            : '将下载并校验最新 glashd 二进制文件，随后平滑重启控制面与 Mihomo（约中断 2 ~ 5 秒）。若新版启动异常将自动回滚。'
        }
        confirmText={confirmAction === 'watchtower' ? '确认触发镜像更新' : '确认立即更新'}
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
