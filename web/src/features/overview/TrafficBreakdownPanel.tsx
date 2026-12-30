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
  { value: 'chain', label: '链路' },
  { value: 'source', label: '设备' },
  { value: 'host', label: '域名' },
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
    <section className="bg-card rounded-panel shadow-card p-4 sm:p-5 flex-1 flex flex-col gap-3.5">
      <div className="flex flex-wrap sm:flex-nowrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 shrink-0">
          <h2 className="text-md font-semibold tracking-[-0.015em] text-ink m-0 whitespace-nowrap">流量排行</h2>
          <Badge variant="tag" size="xs" tone="mute" className="shrink-0">
            {connections.length}
          </Badge>
        </div>
        <div className="order-3 sm:order-2 w-full sm:w-auto sm:ml-auto min-w-0 max-w-full">
          <SegmentedControl
            options={TAB_OPTIONS}
            value={tab}
            onChange={(v) => setTab(v as BreakdownTab)}
            soft
          />
        </div>
        <Button
          size="xs"
          variant="ghost"
          onClick={() => onNavigate('activity')}
          className="order-2 sm:order-3 text-brand-ink hover:text-brand-ink shrink-0"
        >
          明细
          <ArrowUpRight className="w-3.5 h-3.5" />
        </Button>
      </div>

      <div className="px-3.5 py-2.5 rounded-card bg-well flex flex-col sm:flex-row sm:items-center gap-2 sm:gap-3 text-xs tabular">
        <div className="flex items-center justify-between gap-2 sm:contents">
          <span className="inline-flex items-center gap-1.5 text-brand-ink font-medium whitespace-nowrap shrink-0 sm:order-1">
            <span className="status-dot is-ok" />
            代理 {formatBytes(proxyBytes)} ({proxyShare}%)
          </span>
          <span className="inline-flex items-center gap-1.5 text-st-info-tx font-medium whitespace-nowrap shrink-0 sm:order-3">
            <span className="status-dot is-info" />
            直连 {formatBytes(directBytes)} ({directShare}%)
          </span>
        </div>
        <div className="w-full sm:flex-1 sm:min-w-[72px] sm:order-2 h-1.5 rounded-pill bg-well-hover overflow-hidden flex">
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
        {rejectBytes > 0 ? (
          <span className="inline-flex items-center gap-1.5 text-st-err-tx font-medium whitespace-nowrap shrink-0 sm:order-4">
            <span className="status-dot is-err" />
            拒绝 {formatBytes(rejectBytes)}
          </span>
        ) : null}
      </div>

      {rows.length === 0 ? (
        <div className="py-10 text-center text-xs text-quiet flex-1 grid place-items-center">
          暂无活跃流量
        </div>
      ) : (
        <div className="space-y-1 flex-1">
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
                className="px-2.5 py-2 rounded-card flex items-center gap-2 sm:gap-3 hover:bg-well transition-colors"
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

                <div className="hidden sm:block w-24 h-1.5 rounded-pill bg-well overflow-hidden shrink-0">
                  <div
                    className="h-full rounded-pill"
                    style={{
                      width: `${barPct}%`,
                      background: isDirect ? 'var(--st-info-dot)' : 'var(--brand)',
                    }}
                  />
                </div>

                <span className="hidden sm:inline text-xs text-quiet tabular w-9 text-right shrink-0">
                  {row.count}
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
