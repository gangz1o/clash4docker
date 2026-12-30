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
    <Card className="p-3.5 sm:p-5">
      <CardHeader
        title={`节点集合（${providers.length}）`}
        actions={
          <Button
            size="sm"
            variant="secondary"
            className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5"
            disabled={updatingAll || Boolean(busyName)}
            onClick={() => void handleUpdateAll()}
          >
            <RefreshCw className={`w-3.5 h-3.5 shrink-0 ${updatingAll ? 'animate-spin' : ''}`} />
            {updatingAll ? '刷新中...' : '全部刷新'}
          </Button>
        }
      />
      <div className="space-y-2.5">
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
            <div key={p.name} className="p-3 sm:p-3.5 rounded-card bg-well space-y-2">
              <div className="flex items-center justify-between gap-2 flex-nowrap">
                <span className="text-sm sm:text-base font-medium text-ink truncate min-w-0">
                  {p.name}
                </span>
                <Button
                  size="sm"
                  className="h-7 px-2.5 sm:h-8 sm:px-3.5 shrink-0 whitespace-nowrap"
                  disabled={busyName === p.name || updatingAll}
                  onClick={() => void handleUpdate(p.name)}
                >
                  <RefreshCw className={`w-3.5 h-3.5 shrink-0 ${busyName === p.name ? 'animate-spin' : ''}`} />
                  刷新
                </Button>
              </div>
              <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
                <Badge variant="tag" size="xs" tone="info" className="shrink-0 whitespace-nowrap">{p.vehicleType}</Badge>
                <Badge variant="tag" size="xs" tone="mute" className="shrink-0 whitespace-nowrap">{p.proxies?.length ?? 0} 节点</Badge>
                {expireInfo && expireInfo.tone !== 'mute' ? (
                  <Badge
                    variant="pill"
                    size="xs"
                    dot={expireInfo.tone !== 'ok'}
                    tone={expireInfo.tone}
                    tooltip={`到期：${formatUnixDate(info?.Expire)}`}
                    className="shrink-0 whitespace-nowrap"
                  >
                    {expireInfo.label}
                  </Badge>
                ) : null}
                <span className="text-xs text-quiet tabular whitespace-nowrap shrink-0 ml-auto">
                  更新 {formatRelativeTime(p.updatedAt)}
                </span>
              </div>

              {total > 0 ? (
                <div className="space-y-1.5">
                  <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-1 sm:gap-2 text-xs text-ink-2 tabular">
                    <div className="flex items-center gap-x-2 flex-nowrap overflow-x-auto no-scrollbar">
                      <span className="whitespace-nowrap shrink-0">
                        已用 <strong className="text-ink">{formatBytes(used)}</strong> / {formatBytes(total)} ({pct}%)
                      </span>
                      <span className="text-quiet whitespace-nowrap shrink-0">剩 {formatBytes(remaining)}</span>
                    </div>
                    <span className="text-quiet whitespace-nowrap overflow-x-auto no-scrollbar">
                      ↑ {formatBytes(upload)} · ↓ {formatBytes(download)}
                      {info?.Expire ? ` · 到期 ${formatUnixDate(info.Expire)}` : ''}
                    </span>
                  </div>
                  <div className="h-1.5 rounded-full bg-well-hover overflow-hidden">
                    <div
                      className="h-full rounded-full transition-[width]"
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
