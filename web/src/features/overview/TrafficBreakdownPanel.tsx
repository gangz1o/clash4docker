import { ArrowUpRight, Globe, Laptop } from 'lucide-react';
import { useMemo, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { formatBytes } from '@/lib/format';
import type { NavSection } from '@/types/glash';
import type { ConnectionItem } from '@/types/mihomo';

type BreakdownTab = 'chain' | 'source' | 'host';

const TAB_OPTIONS = [
  { value: 'chain', label: '出口链路' },
  { value: 'source', label: '来源设备' },
  { value: 'host', label: '热门域名' },
];

interface BreakdownRow {
  key: string;
  bytes: number;
  count: number;
}

interface TrafficBreakdownPanelProps {
  connections: ConnectionItem[];
  onNavigate: (section: NavSection) => void;
}

function isRejectExit(exit: string): boolean {
  const upper = exit.toUpperCase();
  return upper === 'REJECT' || upper.startsWith('REJECT-');
}

function aggregateConnections(connections: ConnectionItem[], tab: BreakdownTab) {
  const map = new Map<string, BreakdownRow>();
  let totalBytes = 0;
  let directBytes = 0;
  let rejectBytes = 0;
  let proxyBytes = 0;

  for (const conn of connections) {
    const exit = conn.chains?.[0] || 'DIRECT';
    const bytes = (conn.upload ?? 0) + (conn.download ?? 0);
    totalBytes += bytes;
    if (exit === 'DIRECT') directBytes += bytes;
    else if (isRejectExit(exit)) rejectBytes += bytes;
    else proxyBytes += bytes;

    let key = exit;
    if (tab === 'source') {
      key = conn.metadata?.sourceIP || '未知设备';
    } else if (tab === 'host') {
      key =
        conn.metadata?.sniffHost ||
        conn.metadata?.host ||
        conn.metadata?.destinationIP ||
        '未知目标';
    }

    const prev = map.get(key);
    if (prev) {
      prev.bytes += bytes;
      prev.count += 1;
    } else {
      map.set(key, { key, bytes, count: 1 });
    }
  }

  const rows = Array.from(map.values())
    .sort((a, b) => (b.bytes !== a.bytes ? b.bytes - a.bytes : b.count - a.count))
    .slice(0, 6);
  return { rows, totalBytes, directBytes, rejectBytes, proxyBytes };
}

export function TrafficBreakdownPanel({
  connections,
  onNavigate,
}: TrafficBreakdownPanelProps) {
  const [tab, setTab] = useState<BreakdownTab>('chain');
  const { rows, totalBytes, directBytes, rejectBytes, proxyBytes } = useMemo(
    () => aggregateConnections(connections, tab),
    [connections, tab],
  );
  const maxBytes = rows[0]?.bytes ?? 0;
  const proxyShare = totalBytes > 0 ? Math.round((proxyBytes / totalBytes) * 100) : 0;
  const rejectShare = totalBytes > 0 ? Math.round((rejectBytes / totalBytes) * 100) : 0;
  const directShare = totalBytes > 0 ? Math.max(0, 100 - proxyShare - rejectShare) : 0;

  return (
    <section className="instrument-panel flex-1 flex flex-col justify-between divide-y divide-line">
      <div>
        <div className="px-4 sm:px-5 py-3.5 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2.5">
            <h2 className="text-md font-semibold tracking-[-0.015em] text-ink m-0">实时流量排行</h2>
            <Badge variant="tag" size="xs" tone="mute">
              {connections.length} 条
            </Badge>
          </div>
          <div className="flex items-center gap-2 sm:gap-2.5 max-w-full">
            <SegmentedControl
              options={TAB_OPTIONS}
              value={tab}
              onChange={(v) => setTab(v as BreakdownTab)}
              soft
            />
            <Button
              size="xs"
              variant="ghost"
              onClick={() => onNavigate('activity')}
              className="text-brand-ink hover:text-brand-ink"
            >
              明细
              <ArrowUpRight className="w-3.5 h-3.5" />
            </Button>
          </div>
        </div>

        <div className="px-4 sm:px-5 py-2.5 border-t border-line bg-shell flex flex-wrap items-center gap-2.5 sm:gap-3 text-xs tabular">
          <span className="inline-flex items-center gap-1.5 text-brand-ink font-medium">
            <span className="status-dot is-ok" />
            代理 {formatBytes(proxyBytes)} ({proxyShare}%)
          </span>
          <div className="flex-1 min-w-[80px] h-1.5 rounded-full bg-well-hover overflow-hidden flex">
            {proxyShare > 0 ? (
              <div style={{ width: `${proxyShare}%`, background: 'var(--brand)' }} />
            ) : null}
            {directShare > 0 ? (
              <div style={{ width: `${directShare}%`, background: 'var(--st-info-dot)' }} />
            ) : null}
            {rejectShare > 0 ? (
              <div style={{ width: `${rejectShare}%`, background: 'var(--st-err-dot)' }} />
            ) : null}
          </div>
          <span className="inline-flex items-center gap-1.5 text-st-info-tx font-medium">
            <span className="status-dot is-info" />
            直连 {formatBytes(directBytes)} ({directShare}%)
          </span>
          {rejectBytes > 0 ? (
            <span className="inline-flex items-center gap-1.5 text-st-err-tx font-medium">
              <span className="status-dot is-err" />
              拒绝 {formatBytes(rejectBytes)}
            </span>
          ) : null}
        </div>
      </div>

      {rows.length === 0 ? (
        <div className="px-5 py-10 text-center text-sm text-quiet flex-1 grid place-items-center">
          当前暂无活跃连接流量
        </div>
      ) : (
        <div className="divide-y divide-line flex-1">
          {rows.map((row, idx) => {
            const share =
              totalBytes > 0
                ? Math.round((row.bytes / totalBytes) * 100)
                : Math.round((row.count / Math.max(1, connections.length)) * 100);
            const barPct =
              maxBytes > 0
                ? Math.max(5, Math.round((row.bytes / maxBytes) * 100))
                : Math.max(8, share);
            const isDirect = row.key === 'DIRECT';

            return (
              <div
                key={row.key}
                className="px-4 sm:px-5 py-2.5 flex items-center gap-2 sm:gap-3 hover:bg-shell transition-colors"
              >
                <span className="w-4 text-xs mono font-medium text-quiet shrink-0">{idx + 1}</span>

                <div className="flex items-center gap-2 min-w-0 flex-1">
                  {tab === 'chain' ? (
                    <ProxyAvatar name={row.key} size="xs" />
                  ) : tab === 'source' ? (
                    <Laptop className="w-3.5 h-3.5 text-st-info-tx shrink-0" />
                  ) : (
                    <Globe className="w-3.5 h-3.5 text-brand-ink shrink-0" />
                  )}
                  <span
                    className={`truncate text-sm text-ink font-medium ${
                      tab !== 'chain' ? 'mono text-xs' : ''
                    }`}
                  >
                    {row.key}
                  </span>
                </div>

                <div className="hidden sm:block w-24 h-1.5 rounded-full bg-well overflow-hidden shrink-0">
                  <div
                    className="h-full rounded-full"
                    style={{
                      width: `${barPct}%`,
                      background: isDirect ? 'var(--st-info-dot)' : 'var(--brand)',
                    }}
                  />
                </div>

                <span className="hidden sm:inline text-xs text-ink-2 tabular w-10 text-right shrink-0">
                  {row.count} 条
                </span>
                <span className="text-xs mono font-medium text-ink w-14 sm:w-16 text-right shrink-0">
                  {formatBytes(row.bytes)}
                </span>
                <span
                  className={`text-xs mono font-medium w-8 sm:w-9 text-right shrink-0 ${
                    isDirect ? 'text-st-info-tx' : 'text-brand-ink'
                  }`}
                >
                  {share}%
                </span>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
