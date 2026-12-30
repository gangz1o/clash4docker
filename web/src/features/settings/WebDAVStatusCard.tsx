import {
  AlertTriangle,
  ArrowDownToLine,
  ArrowUpFromLine,
  CheckCircle2,
  Cloud,
  CloudOff,
  Lock,
  RefreshCw,
} from 'lucide-react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { formatRelativeTime } from '@/lib/format';
import type {
  WebDAVBundleSummary,
  WebDAVStatusReport,
  WebDAVSyncStatusState,
} from '@/types/webdav';

const STATUS_META: Record<WebDAVSyncStatusState, { label: string; tone: BadgeTone }> = {
  unconfigured: { label: '未启用', tone: 'mute' },
  remote_empty: { label: '云端待初始化', tone: 'info' },
  in_sync: { label: '已同步', tone: 'ok' },
  local_ahead: { label: '本机待推送', tone: 'brand' },
  remote_ahead: { label: '云端有更新', tone: 'info' },
  conflict: { label: '双向冲突', tone: 'warn' },
  error: { label: '连接异常', tone: 'err' },
};

function formatSummary(s?: WebDAVBundleSummary | null): string {
  if (!s) return '0 配置源 · 0 规则';
  const parts = [`${s.profileCount ?? 0} 配置源`, `${s.ruleCount ?? 0} 规则`];
  if (s.ruleSetCount > 0) parts.push(`${s.ruleSetCount} 规则集`);
  if (s.chainCount > 0) parts.push(`${s.chainCount} 链式代理`);
  if (s.pluginCount > 0) parts.push(`${s.pluginCount} 插件`);
  return parts.join(' · ');
}

function formatValidTime(raw?: string): string {
  if (!raw || raw.startsWith('0001-01-01')) return '';
  const d = new Date(raw);
  if (Number.isNaN(d.getTime()) || d.getUTCFullYear() < 1971) return '';
  return formatRelativeTime(raw);
}

interface WebDAVStatusCardProps {
  report: WebDAVStatusReport;
  dirty: boolean;
  readOnly: boolean;
  probing: boolean;
  busyAction: string;
  onProbe: () => void;
  onSync: (action: 'auto' | 'push' | 'pull' | 'force_push' | 'force_pull') => void;
}

export function WebDAVStatusCard({
  report,
  dirty,
  readOnly,
  probing,
  busyAction,
  onProbe,
  onSync,
}: WebDAVStatusCardProps) {
  const meta = STATUS_META[report.syncStatus] ?? STATUS_META.unconfigured;
  const ready = report.config.enabled && Boolean(report.config.url?.trim());
  const disabledOps = readOnly || !ready || dirty || Boolean(busyAction);
  const remote = report.remote;
  const state = report.config.state;
  const lastSyncText = formatValidTime(state?.lastSyncAt);
  const remoteUpdatedText = formatValidTime(remote?.updatedAt) || '--';

  return (
    <Card>
      <CardHeader
        title="云端同步状态"
        description={report.statusMessage || '多平台共享配置与状态对比'}
        actions={
          <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap shrink-0">
            <Badge tone={meta.tone} dot className="whitespace-nowrap shrink-0">
              {meta.label}
            </Badge>
            <Button
              size="sm"
              variant="secondary"
              className="shrink-0"
              disabled={!ready || probing || Boolean(busyAction)}
              onClick={onProbe}
            >
              <RefreshCw className={`w-3.5 h-3.5 ${probing ? 'animate-spin' : ''}`} />
              {probing ? '探测中...' : '检查云端'}
            </Button>
          </div>
        }
      />

      <div className="space-y-3.5">
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
          <div className="rounded-card bg-well px-3.5 py-3 space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-ink truncate">
                本机 · {report.config.deviceName || '未命名设备'}
              </span>
              <Badge size="xs" tone="mute">
                {report.platform}
              </Badge>
            </div>
            <div className="text-xs text-ink-2">{formatSummary(report.localSummary)}</div>
            <div className="flex items-center justify-between gap-2 text-2xs text-quiet">
              <span className="mono">指纹 {(report.localHash || '').slice(0, 8) || '-'}</span>
              <span>{lastSyncText ? `上次同步：${lastSyncText}` : '从未同步'}</span>
            </div>
          </div>

          <div className="rounded-card bg-well px-3.5 py-3 space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 text-xs font-medium text-ink truncate">
                {remote ? <Cloud className="w-3.5 h-3.5 text-brand-ink shrink-0" /> : <CloudOff className="w-3.5 h-3.5 text-quiet shrink-0" />}
                {remote ? `云端 · ${remote.sourceDevice || '未知设备'}` : '云端同步档'}
              </span>
              {remote ? (
                <div className="flex items-center gap-1 shrink-0">
                  <Badge size="xs" tone="brand">
                    v{remote.revision}
                  </Badge>
                  {remote.encrypted ? (
                    <Badge size="xs" tone="ok">
                      <Lock className="w-2.5 h-2.5" />
                      E2EE
                    </Badge>
                  ) : null}
                </div>
              ) : null}
            </div>
            <div className="text-xs text-ink-2">
              {remote
                ? formatSummary(remote.summary)
                : state?.lastSyncedRevision
                  ? `上次记录 v${state.lastSyncedRevision}（点击「检查云端」刷新）`
                  : '尚未检测到云端同步档'}
            </div>
            <div className="flex items-center justify-between gap-2 text-2xs text-quiet">
              <span className="mono">
                {remote ? `指纹 ${(remote.contentHash || '').slice(0, 8) || '-'}` : report.config.remoteDir || '/glash'}
              </span>
              <span>
                {remote
                  ? `${remote.sourceOs || ''} · ${remoteUpdatedText}`
                  : state?.lastRemoteDevice
                    ? `来源：${state.lastRemoteDevice}`
                    : '等待首次推送'}
              </span>
            </div>
          </div>
        </div>

        {report.syncStatus === 'conflict' && !readOnly ? (
          <div className="rounded-card bg-st-warn-bg px-3.5 py-3 space-y-2.5">
            <div className="flex items-start gap-2 text-xs text-st-warn-tx">
              <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />
              <div className="space-y-0.5">
                <div className="font-medium">检测到本机与云端均有改动</div>
                <div className="opacity-90">
                  请选择以哪一端为准。覆盖本机前会自动保存本地历史快照，随时可在快照中回滚。
                </div>
              </div>
            </div>
            <div className="flex flex-wrap gap-2">
              <Button
                size="xs"
                variant="secondary"
                disabled={disabledOps}
                onClick={() => onSync('force_pull')}
              >
                <ArrowDownToLine className="w-3.5 h-3.5" />
                以云端为准（拉取覆盖本机）
              </Button>
              <Button
                size="xs"
                variant="primary"
                disabled={disabledOps}
                onClick={() => onSync('force_push')}
              >
                <ArrowUpFromLine className="w-3.5 h-3.5" />
                以本机为准（推送覆盖云端）
              </Button>
            </div>
          </div>
        ) : null}

        {state?.lastSyncError && report.syncStatus !== 'in_sync' ? (
          <div className="rounded-card bg-st-err-bg px-3.5 py-2 text-xs text-st-err-tx break-words">
            最近同步异常：{state.lastSyncError}
          </div>
        ) : null}

        {dirty ? (
          <div className="rounded-card bg-st-warn-bg px-3.5 py-2 text-xs text-st-warn-tx">
            当前连接或同步配置有未保存修改，请先点击下方「保存配置」后再执行同步。
          </div>
        ) : null}

        <div className="flex items-center gap-2 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
          <Button
            size="sm"
            variant="primary"
            className="shrink-0"
            disabled={disabledOps}
            onClick={() => onSync('auto')}
          >
            <CheckCircle2 className="w-3.5 h-3.5" />
            {busyAction === 'auto' ? '同步中...' : '智能同步'}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            className="shrink-0"
            disabled={disabledOps}
            onClick={() => onSync('push')}
          >
            <ArrowUpFromLine className="w-3.5 h-3.5" />
            {busyAction === 'push' ? '推送中...' : '推送至云端'}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            className="shrink-0"
            disabled={disabledOps}
            onClick={() => onSync('pull')}
          >
            <ArrowDownToLine className="w-3.5 h-3.5" />
            {busyAction === 'pull' ? '拉取中...' : '从云端拉取'}
          </Button>
        </div>
      </div>
    </Card>
  );
}
