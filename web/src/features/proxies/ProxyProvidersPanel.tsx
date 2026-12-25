import { RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { useToast } from '@/context/ToastContext';
import {
  formatBytes,
  formatRelativeTime,
  formatRemainingDays,
  formatUnixDate,
} from '@/lib/format';
import type { ProxyProvider } from '@/types/mihomo';

interface ProxyProvidersPanelProps {
  backendId: string;
  providers: ProxyProvider[];
  onUpdated: () => Promise<void>;
}

export function ProxyProvidersPanel({
  backendId,
  providers,
  onUpdated,
}: ProxyProvidersPanelProps) {
  const { push } = useToast();
  const [busyName, setBusyName] = useState('');
  const [updatingAll, setUpdatingAll] = useState(false);

  if (providers.length === 0) return null;

  const handleUpdate = async (name: string) => {
    setBusyName(name);
    try {
      await mihomoApi.updateProxyProvider(backendId, name);
      await onUpdated();
      push('ok', `节点集合「${name}」已刷新`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '刷新失败');
    } finally {
      setBusyName('');
    }
  };

  const handleUpdateAll = async () => {
    if (updatingAll || providers.length === 0) return;
    setUpdatingAll(true);
    let ok = 0;
    let fail = 0;
    try {
      await Promise.all(
        providers.map(async (p) => {
          try {
            await mihomoApi.updateProxyProvider(backendId, p.name);
            ok += 1;
          } catch {
            fail += 1;
          }
        }),
      );
      await onUpdated();
      if (fail === 0) push('ok', `全部 ${ok} 个节点集合已刷新`);
      else push('warn', `已刷新 ${ok} 个节点集合，${fail} 个失败`);
    } finally {
      setUpdatingAll(false);
    }
  };

  return (
    <Card>
      <CardHeader
        title={`节点集合（Proxy Providers · ${providers.length}）`}
        actions={
          <Button
            size="sm"
            variant="secondary"
            disabled={updatingAll || Boolean(busyName)}
            onClick={() => void handleUpdateAll()}
          >
            <RefreshCw className={`w-3.5 h-3.5 ${updatingAll ? 'animate-spin' : ''}`} />
            {updatingAll ? '全部刷新中...' : '全部刷新'}
          </Button>
        }
      />
      <div className="divide-y divide-line">
        {providers.map((p) => {
          const info = p.subscriptionInfo;
          const upload = info?.Upload ?? 0;
          const download = info?.Download ?? 0;
          const total = info?.Total ?? 0;
          const used = upload + download;
          const remaining = total > 0 ? Math.max(0, total - used) : 0;
          const pct = total > 0 ? Math.min(100, Math.round((used / total) * 100)) : 0;
          const expireInfo = info?.Expire ? formatRemainingDays(info.Expire) : null;
          const barColor =
            pct >= 90 ? 'var(--st-err-dot)' : pct >= 70 ? 'var(--st-warn-dot)' : 'var(--brand)';

          return (
            <div key={p.name} className="py-3 first:pt-0 last:pb-0 space-y-2">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5 flex-wrap">
                    <span className="text-base font-medium text-ink mr-0.5">{p.name}</span>
                    <Badge variant="tag" size="xs" tone="info">{p.vehicleType}</Badge>
                    <Badge variant="tag" size="xs" tone="mute">{p.proxies?.length ?? 0} 节点</Badge>
                    {expireInfo && expireInfo.tone !== 'mute' ? (
                      <Badge
                        variant="pill"
                        size="xs"
                        dot={expireInfo.tone !== 'ok'}
                        tone={expireInfo.tone}
                        title={`到期时间：${formatUnixDate(info?.Expire)}`}
                      >
                        {expireInfo.label}
                      </Badge>
                    ) : null}
                  </div>
                  <div className="text-xs text-quiet mt-0.5 tabular">
                    上次更新：{formatRelativeTime(p.updatedAt)}
                  </div>
                </div>
                <Button
                  size="sm"
                  disabled={busyName === p.name || updatingAll}
                  onClick={() => void handleUpdate(p.name)}
                >
                  <RefreshCw className={`w-3.5 h-3.5 ${busyName === p.name ? 'animate-spin' : ''}`} />
                  刷新
                </Button>
              </div>

              {total > 0 ? (
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-ink-2 tabular">
                    <span>
                      已用 <strong className="text-ink">{formatBytes(used)}</strong> / {formatBytes(total)} ({pct}%)
                      <span className="text-quiet ml-2">剩余 {formatBytes(remaining)}</span>
                    </span>
                    <span className="text-quiet">
                      ↑ {formatBytes(upload)} · ↓ {formatBytes(download)}
                      {info?.Expire ? ` · 到期 ${formatUnixDate(info.Expire)}` : ''}
                    </span>
                  </div>
                  <div className="h-1.5 rounded-full bg-well overflow-hidden">
                    <div
                      className="h-full rounded-full transition-all"
                      style={{ width: `${pct}%`, background: barColor }}
                    />
                  </div>
                </div>
              ) : null}
            </div>
          );
        })}
      </div>
    </Card>
  );
}
