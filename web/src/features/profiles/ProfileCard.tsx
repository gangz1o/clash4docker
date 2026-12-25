import { CheckCircle2, Edit3, RefreshCw, Trash2 } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { formatBytes, formatRelativeTime, formatUnixDate } from '@/lib/format';
import type { Profile } from '@/types/glash';

interface ProfileCardProps {
  profile: Profile;
  active: boolean;
  readOnly: boolean;
  refreshing: boolean;
  onActivate: () => void;
  onRefresh: () => void;
  onEdit: () => void;
  onDelete: () => void;
}

export function ProfileCard({
  profile,
  active,
  readOnly,
  refreshing,
  onActivate,
  onRefresh,
  onEdit,
  onDelete,
}: ProfileCardProps) {
  const ui = profile.userInfo;
  const used = ui ? ui.upload + ui.download : 0;
  const pct = ui && ui.total > 0 ? Math.min(100, Math.round((used / ui.total) * 100)) : 0;

  return (
    <Card className={`p-4 transition-colors ${active ? 'border-brand-bd' : ''}`}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1">
          <div className="flex items-center gap-2 flex-wrap">
            <h3 className="text-md font-semibold tracking-[-0.015em] text-ink m-0 truncate">
              {profile.name}
            </h3>
            <Badge tone={profile.type === 'subscription' ? 'info' : 'mute'}>
              {profile.type === 'subscription' ? '远程订阅' : '本地 YAML'}
            </Badge>
            {active ? (
              <Badge tone="ok">
                <CheckCircle2 className="w-3 h-3" />
                当前激活
              </Badge>
            ) : null}
            {profile.lastStatus === 'error' ? <Badge tone="err">上次更新失败</Badge> : null}
          </div>

          {profile.url ? (
            <div className="text-xs mono text-quiet truncate max-w-xl">{profile.url}</div>
          ) : null}

          <div className="text-xs text-ink-2 flex flex-wrap gap-x-4 gap-y-1 tabular">
            <span>更新：{formatRelativeTime(profile.updatedAt)}</span>
            {profile.sizeBytes ? <span>大小：{formatBytes(profile.sizeBytes)}</span> : null}
            {profile.cron ? <span className="mono">定时：{profile.cron}</span> : null}
          </div>
        </div>

        <div className="flex items-center gap-1.5 flex-wrap">
          {!active && !readOnly ? (
            <Button size="sm" variant="primary" onClick={onActivate}>
              启用
            </Button>
          ) : null}
          {profile.type === 'subscription' && !readOnly ? (
            <Button size="sm" disabled={refreshing} onClick={onRefresh}>
              <RefreshCw className={`w-3.5 h-3.5 ${refreshing ? 'animate-spin' : ''}`} />
              更新
            </Button>
          ) : null}
          {!readOnly ? (
            <Button size="sm" variant="ghost" onClick={onEdit} aria-label="编辑配置源">
              <Edit3 className="w-3.5 h-3.5" />
            </Button>
          ) : null}
          {!active && !readOnly ? (
            <Button size="sm" variant="danger" onClick={onDelete} aria-label="删除配置源">
              <Trash2 className="w-3.5 h-3.5" />
            </Button>
          ) : null}
        </div>
      </div>

      {ui && ui.total > 0 ? (
        <div className="mt-3 pt-3 border-t border-line space-y-1.5">
          <div className="flex items-center justify-between text-xs text-ink-2 tabular">
            <span>
              流量已用 {formatBytes(used)} / {formatBytes(ui.total)} ({pct}%)
            </span>
            <span>到期：{formatUnixDate(ui.expire)}</span>
          </div>
          <div className="h-1.5 rounded-full bg-well overflow-hidden">
            <div
              className="h-full rounded-full transition-all"
              style={{
                width: `${pct}%`,
                background: pct > 85 ? 'var(--st-err-dot)' : 'var(--brand)',
              }}
            />
          </div>
        </div>
      ) : null}

      {profile.lastError ? (
        <div className="mt-2.5 text-xs px-3 py-2 rounded-sm bg-st-err-bg text-st-err-tx border border-st-err-bd break-words">
          {profile.lastError}
        </div>
      ) : null}
    </Card>
  );
}
