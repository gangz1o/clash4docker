import type { ConnectionSpeed } from '@/hooks/useMihomoConnections';
import type { ConnectionItem } from '@/types/mihomo';

export type ConnViewMode = 'active' | 'closed';
export type ConnFilterChip = 'all' | 'proxy' | 'direct' | 'reject' | 'tcp' | 'udp';
export type ConnSortKey = 'speed' | 'traffic' | 'duration';
export type SortDir = 'desc' | 'asc';

export const FILTER_CHIPS: { id: ConnFilterChip; label: string }[] = [
  { id: 'all', label: '全部' },
  { id: 'proxy', label: '代理' },
  { id: 'direct', label: '直连' },
  { id: 'reject', label: '拒绝' },
  { id: 'tcp', label: 'TCP' },
  { id: 'udp', label: 'UDP' },
];

export const CONN_PERSIST = {
  queryKey: 'glash-search-connections',
  viewKey: 'glash-activity-conn-view',
  chipKey: 'glash-activity-conn-chip',
  viewModes: ['active', 'closed'] as readonly ConnViewMode[],
  chipIds: FILTER_CHIPS.map((c) => c.id) as readonly ConnFilterChip[],
};

export function classifyConnection(c: ConnectionItem): 'proxy' | 'direct' | 'reject' {
  const exit = (c.chains?.[0] || '').toUpperCase();
  if (exit === 'DIRECT') return 'direct';
  if (exit === 'REJECT' || exit.startsWith('REJECT-')) return 'reject';
  return 'proxy';
}

export function matchesConnFilter(
  c: ConnectionItem,
  chip: ConnFilterChip,
  query: string,
): boolean {
  if (chip === 'tcp' && c.metadata.network.toLowerCase() !== 'tcp') return false;
  if (chip === 'udp' && c.metadata.network.toLowerCase() !== 'udp') return false;
  if (chip === 'proxy' || chip === 'direct' || chip === 'reject') {
    if (classifyConnection(c) !== chip) return false;
  }
  if (!query) return true;
  const q = query.toLowerCase();
  return (
    (c.metadata.host || '').toLowerCase().includes(q) ||
    (c.metadata.sniffHost || '').toLowerCase().includes(q) ||
    (c.metadata.destinationIP || '').toLowerCase().includes(q) ||
    (c.metadata.sourceIP || '').toLowerCase().includes(q) ||
    (c.metadata.processPath || '').toLowerCase().includes(q) ||
    (c.rule || '').toLowerCase().includes(q) ||
    (c.rulePayload || '').toLowerCase().includes(q) ||
    c.chains.join(' ').toLowerCase().includes(q)
  );
}

export function sortConnections<T extends ConnectionItem>(
  list: T[],
  sortKey: ConnSortKey,
  sortDir: SortDir,
  speeds: Record<string, ConnectionSpeed>,
): T[] {
  const mul = sortDir === 'desc' ? -1 : 1;
  return [...list].sort((a, b) => {
    let diff = 0;
    if (sortKey === 'speed') {
      const sa = (speeds[a.id]?.downSpeed ?? 0) + (speeds[a.id]?.upSpeed ?? 0);
      const sb = (speeds[b.id]?.downSpeed ?? 0) + (speeds[b.id]?.upSpeed ?? 0);
      diff = sa - sb;
      if (diff === 0) diff = a.download + a.upload - (b.download + b.upload);
    } else if (sortKey === 'traffic') {
      diff = a.download + a.upload - (b.download + b.upload);
    } else {
      const ta = Date.parse(a.start) || 0;
      const tb = Date.parse(b.start) || 0;
      // longer duration = earlier start timestamp
      diff = tb - ta;
    }
    return diff * mul;
  });
}
