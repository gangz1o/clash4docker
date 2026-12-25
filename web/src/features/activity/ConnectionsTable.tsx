import { Pause, Play, Search, Trash2, X } from 'lucide-react';
import { useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Input } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { ConnectionDetailDrawer } from '@/features/activity/ConnectionDetailDrawer';
import { useMihomoConnections } from '@/hooks/useMihomoConnections';
import { formatBytes, formatDuration } from '@/lib/format';
import type { ConnectionItem } from '@/types/mihomo';

export function ConnectionsTable() {
  const { activeBackendId } = useAppSession();
  const { push } = useToast();
  const [paused, setPaused] = useState(false);
  const [query, setQuery] = useState('');
  const [selected, setSelected] = useState<ConnectionItem | null>(null);

  const { connections, downloadTotal, uploadTotal, connected } = useMihomoConnections(
    activeBackendId,
    true,
    paused,
  );

  const filtered = connections.filter((c) => {
    if (!query) return true;
    const q = query.toLowerCase();
    return (
      (c.metadata.host || '').toLowerCase().includes(q) ||
      (c.metadata.destinationIP || '').toLowerCase().includes(q) ||
      (c.metadata.sourceIP || '').toLowerCase().includes(q) ||
      (c.rule || '').toLowerCase().includes(q) ||
      c.chains.join(' ').toLowerCase().includes(q)
    );
  });

  const closeOne = async (id: string) => {
    try {
      await mihomoApi.closeConnection(activeBackendId, id);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '断开连接失败');
    }
  };

  const closeAll = async () => {
    if (!window.confirm('确认断开当前所有活跃连接吗？')) return;
    try {
      await mihomoApi.closeAllConnections(activeBackendId);
      push('ok', '已断开全部活跃连接');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '操作失败');
    }
  };

  return (
    <>
      <Card className="p-0 overflow-hidden">
        <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2.5 flex-wrap text-sm tabular">
            <Badge tone={connected ? 'ok' : 'mute'} dot>
              {connected ? 'WS 实时' : '连接中'}
            </Badge>
            <span className="font-medium text-ink">{filtered.length} 条活跃连接</span>
            <span className="text-quiet text-xs">
              累计 ↓ {formatBytes(downloadTotal)} · ↑ {formatBytes(uploadTotal)}
            </span>
          </div>

          <div className="flex items-center gap-2 flex-wrap">
            <div className="relative w-52">
              <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2" />
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="搜索域名 / IP / 链路..."
                className="pl-8 h-8 text-xs"
              />
            </div>
            <Button size="sm" onClick={() => setPaused((v) => !v)}>
              {paused ? <Play className="w-3.5 h-3.5" /> : <Pause className="w-3.5 h-3.5" />}
              {paused ? '继续' : '暂停'}
            </Button>
            <Button size="sm" variant="danger" onClick={() => void closeAll()}>
              <Trash2 className="w-3.5 h-3.5" />
              全部断开
            </Button>
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>目标主机</th>
                <th>链路</th>
                <th>规则</th>
                <th className="text-right">下载 / 上传</th>
                <th className="text-right">时长</th>
                <th className="text-right">操作</th>
              </tr>
            </thead>
            <tbody>
              {filtered.slice(0, 150).map((c) => (
                <tr key={c.id} className="cursor-pointer" onClick={() => setSelected(c)}>
                  <td className="max-w-[260px]">
                    <div className="mono text-sm truncate text-ink">
                      {c.metadata.host || c.metadata.destinationIP}:{c.metadata.destinationPort}
                    </div>
                    <div className="text-2xs text-quiet mono">
                      {c.metadata.network.toUpperCase()} · {c.metadata.sourceIP}
                    </div>
                  </td>
                  <td className="text-sm text-ink-2 max-w-[200px] truncate">{c.chains[0] || '-'}</td>
                  <td>
                    <Badge variant="tag" size="xs" tone="mute">
                      {c.rule}
                    </Badge>
                  </td>
                  <td className="mono text-right text-xs whitespace-nowrap">
                    {formatBytes(c.download)} / {formatBytes(c.upload)}
                  </td>
                  <td className="mono text-right text-xs text-quiet">
                    {formatDuration(c.start)}
                  </td>
                  <td className="text-right" onClick={(e) => e.stopPropagation()}>
                    <Button size="sm" variant="ghost" onClick={() => void closeOne(c.id)}>
                      <X className="w-3.5 h-3.5" />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      <ConnectionDetailDrawer
        connection={selected}
        onClose={() => setSelected(null)}
        onCloseConnection={(id) => void closeOne(id)}
      />
    </>
  );
}
