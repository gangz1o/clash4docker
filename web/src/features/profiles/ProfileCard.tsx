import {
  Check,
  CheckCircle2,
  Copy,
  Edit3,
  Eye,
  EyeOff,
  FileCode2,
  Layers,
  Loader2,
  RefreshCw,
  Trash2,
} from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Tooltip } from '@/components/ui/Tooltip';
import { useToast } from '@/context/ToastContext';
import { useCopyFeedback } from '@/hooks/useCopyFeedback';
import {
  formatBytes,
  formatRelativeTime,
  formatRemainingDays,
  formatUnixDate,
} from '@/lib/format';
import type { Profile } from '@/types/glash';

interface ProfileCardProps {
  profile: Profile;
  active: boolean;
  readOnly: boolean;
  refreshing: boolean;
  activating: boolean;
  onActivate: () => void;
  onRefresh: () => void;
  onEdit: () => void;
  onViewYaml: () => void;
  onDelete: () => void;
}

const TYPE_META = {
  subscription: { label: '远程订阅', tone: 'info' as const },
  nodes: { label: '自建节点', tone: 'brand' as const },
  local: { label: '本地 YAML', tone: 'mute' as const },
  composite: { label: '多源融合', tone: 'ai' as const },
};

function maskUrl(raw: string): string {
  try {
    const u = new URL(raw);
    return `${u.protocol}//${u.host}/••••••`;
  } catch {
    return raw.length > 24 ? `${raw.slice(0, 16)}••••••` : '••••••';
  }
}

export function ProfileCard({
  profile,
  active,
  readOnly,
  refreshing,
  activating,
  onActivate,
  onRefresh,
  onEdit,
  onViewYaml,
  onDelete,
}: ProfileCardProps) {
  const { push } = useToast();
  const [showUrl, setShowUrl] = useState(false);
  const { copied: copiedUrl, copy } = useCopyFeedback(1400);

  const ui = profile.userInfo;
  const used = ui ? ui.upload + ui.download : 0;
  const remaining = ui && ui.total > 0 ? Math.max(0, ui.total - used) : 0;
  const pct = ui && ui.total > 0 ? Math.min(100, Math.round((used / ui.total) * 100)) : 0;
  const meta =
    profile.type === 'local' && profile.sourceFormat === 'nodes'
      ? TYPE_META.nodes
      : TYPE_META[profile.type] ?? TYPE_META.local;
  const expireInfo = ui?.expire ? formatRemainingDays(ui.expire) : null;
  const barColor =
    pct >= 90 ? 'var(--st-err-dot)' : pct >= 70 ? 'var(--st-warn-dot)' : 'var(--brand)';

  const handleCopyUrl = async () => {
    if (!profile.url) return;
    if (await copy(profile.url)) {
      push('ok', '已复制订阅链接');
    } else {
      push('err', '复制失败');
    }
  };

  return (
    <Card className={`p-4 sm:p-5 transition-shadow ${active ? 'ring-2 ring-brand/25' : ''}`}>
      <div className="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-2.5 sm:gap-3">
        <div className="min-w-0 space-y-1.5 flex-1">
          <div className="flex items-center justify-between sm:justify-start gap-2 min-w-0">
            <h3 className="text-md font-semibold tracking-[-0.015em] text-ink m-0 truncate min-w-0">
              {profile.name}
            </h3>
            {active || profile.lastStatus === 'error' ? (
              <div className="flex items-center gap-1.5 shrink-0">
                {active ? (
                  <Badge variant="pill" size="xs" tone="ok" className="shrink-0">
                    <CheckCircle2 className="w-3 h-3" />
                    使用中
                  </Badge>
                ) : null}
                {profile.lastStatus === 'error' ? (
                  <Badge variant="pill" size="xs" dot tone="err" className="shrink-0">更新失败</Badge>
                ) : null}
              </div>
            ) : null}
          </div>

          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
            <Badge variant="tag" size="xs" tone={meta.tone} className="shrink-0">
              {profile.type === 'composite' ? <Layers className="w-3 h-3" /> : null}
              {meta.label}
            </Badge>
            {profile.overrideMode === 'isolated' ? (
              <Badge variant="tag" size="xs" tone="warn" className="shrink-0">独立覆写</Badge>
            ) : profile.overrideMode === 'merged' ? (
              <Badge variant="tag" size="xs" tone="info" className="shrink-0">叠加覆写</Badge>
            ) : null}
            {expireInfo && expireInfo.tone !== 'mute' ? (
              <Badge
                variant="pill"
                size="xs"
                dot={expireInfo.tone !== 'ok'}
                tone={expireInfo.tone}
                tooltip={`到期：${formatUnixDate(ui?.expire)}`}
                className="shrink-0"
              >
                {expireInfo.label}
              </Badge>
            ) : null}
            {profile.type === 'composite' && profile.sourceIds?.length ? (
              <Badge variant="tag" size="xs" tone="mute" className="shrink-0">
                融合 {profile.sourceIds.length} 源
              </Badge>
            ) : null}
          </div>

          {profile.url ? (
            <div className="flex items-center gap-1 max-w-xl min-w-0">
              <Tooltip content={showUrl ? profile.url : '显示完整链接'}>
                <span className="text-xs mono text-quiet truncate min-w-0 flex-1">
                  {showUrl ? profile.url : maskUrl(profile.url)}
                </span>
              </Tooltip>
              <Button
                size="icon-xs"
                variant="ghost"
                className="shrink-0"
                onClick={() => setShowUrl((v) => !v)}
                aria-label={showUrl ? '隐藏链接' : '显示链接'}
                tooltip={showUrl ? '隐藏链接' : '显示链接'}
              >
                {showUrl ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
              </Button>
              <Button
                size="icon-xs"
                variant="ghost"
                className="shrink-0"
                onClick={() => void handleCopyUrl()}
                aria-label="复制链接"
                tooltip="复制链接"
              >
                {copiedUrl ? <Check className="w-3.5 h-3.5 text-st-ok-tx" /> : <Copy className="w-3.5 h-3.5" />}
              </Button>
            </div>
          ) : null}

          <div className="text-xs text-ink-2 flex items-center gap-x-3 flex-nowrap overflow-x-auto no-scrollbar whitespace-nowrap tabular">
            <span className="shrink-0">更新 {formatRelativeTime(profile.updatedAt)}</span>
            {profile.nodeCount ? <span className="shrink-0">{profile.nodeCount} 节点</span> : null}
            {profile.sizeBytes ? <span className="shrink-0">{formatBytes(profile.sizeBytes)}</span> : null}
            {profile.cron ? <span className="mono shrink-0">{profile.cron}</span> : null}
          </div>
        </div>

        <div className="flex items-center justify-end sm:justify-start gap-1.5 flex-nowrap overflow-x-auto no-scrollbar w-full sm:w-auto pt-1 sm:pt-0 shrink-0">
          {!active && !readOnly ? (
            <Button size="sm" variant="primary" className="px-3 shrink-0" disabled={activating} onClick={onActivate}>
              {activating ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : null}
              {activating ? '切换中...' : '启用'}
            </Button>
          ) : null}
          {(profile.type === 'subscription' || profile.type === 'composite') && !readOnly ? (
            <Button size="sm" className="px-3 shrink-0" disabled={refreshing || activating} onClick={onRefresh}>
              <RefreshCw className={`w-3.5 h-3.5 ${refreshing ? 'animate-spin' : ''}`} />
              {profile.type === 'composite' ? '同步' : '更新'}
            </Button>
          ) : null}
          <Button size="icon-sm" variant="ghost" className="shrink-0" onClick={onViewYaml} tooltip="原始 YAML" aria-label="查看原始 YAML">
            <FileCode2 className="w-3.5 h-3.5" />
          </Button>
          {!readOnly ? (
            <Button size="icon-sm" variant="ghost" className="shrink-0" onClick={onEdit} tooltip="编辑" aria-label="编辑配置源">
              <Edit3 className="w-3.5 h-3.5" />
            </Button>
          ) : null}
          {!active && !readOnly ? (
            <Button size="icon-sm" variant="danger" className="shrink-0" disabled={activating} onClick={onDelete} tooltip="删除" aria-label="删除配置源">
              <Trash2 className="w-3.5 h-3.5" />
            </Button>
          ) : null}
        </div>
      </div>

      {ui && ui.total > 0 ? (
        <div className="mt-3.5 p-3 rounded-card bg-well space-y-2">
          <div className="flex items-center justify-between gap-2 text-xs text-ink-2 tabular whitespace-nowrap overflow-x-auto no-scrollbar">
            <span className="shrink-0">
              已用 <strong className="text-ink">{formatBytes(used)}</strong> / {formatBytes(ui.total)} ({pct}%)
            </span>
            <span className="text-quiet shrink-0">剩 {formatBytes(remaining)}</span>
          </div>
          <div className="h-1.5 rounded-full bg-well-hover overflow-hidden">
            <div
              className="h-full rounded-full transition-[width]"
              style={{ width: `${pct}%`, background: barColor }}
            />
          </div>
          <div className="flex items-center justify-between gap-2 text-2xs sm:text-xs text-quiet tabular whitespace-nowrap overflow-x-auto no-scrollbar">
            <span className="shrink-0">↑ {formatBytes(ui.upload)} · ↓ {formatBytes(ui.download)}</span>
            <span className="shrink-0">到期 {formatUnixDate(ui.expire)}</span>
          </div>
        </div>
      ) : null}

      {profile.lastError ? (
        <div className="mt-3 text-xs px-3.5 py-2.5 rounded-card bg-st-err-bg text-st-err-tx break-words">
          {profile.lastError}
        </div>
      ) : null}
    </Card>
  );
}
