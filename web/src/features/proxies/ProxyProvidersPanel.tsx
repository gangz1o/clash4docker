import { RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { useToast } from '@/context/ToastContext';
import { formatRelativeTime } from '@/lib/format';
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

  return (
    <Card>
      <CardHeader title="节点集合（Proxy Providers）" />
      <div className="divide-y divide-line">
        {providers.map((p) => (
          <div key={p.name} className="flex flex-wrap items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0">
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className="text-base font-medium text-ink">{p.name}</span>
                <Badge tone="info">{p.vehicleType}</Badge>
                <Badge tone="mute">{p.proxies?.length ?? 0} 节点</Badge>
              </div>
              <div className="text-xs text-quiet mt-0.5 tabular">
                上次更新：{formatRelativeTime(p.updatedAt)}
              </div>
            </div>
            <Button
              size="sm"
              disabled={busyName === p.name}
              onClick={() => void handleUpdate(p.name)}
            >
              <RefreshCw className={`w-3.5 h-3.5 ${busyName === p.name ? 'animate-spin' : ''}`} />
              刷新
            </Button>
          </div>
        ))}
      </div>
    </Card>
  );
}
