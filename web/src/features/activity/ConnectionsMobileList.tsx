import { ArrowDown, ArrowUp, X } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { PillChip } from '@/components/ui/PillChip';
import type { ConnSortKey, SortDir } from '@/features/activity/connectionsHelpers';
import type { ConnectionSpeed } from '@/hooks/useMihomoConnections';
import { formatBytes, formatDuration, formatSpeed } from '@/lib/format';
import type { ConnectionItem } from '@/types/mihomo';

const SORT_ITEMS: { key: ConnSortKey; label: string }[] = [
  { key: 'speed', label: '速率' },
  { key: 'traffic', label: '流量' },
  { key: 'duration', label: '时长' },
];

interface ConnectionsMobileListProps {
  items: ConnectionItem[];
  speeds: Record<string, ConnectionSpeed>;
  isActiveView: boolean;
  sortKey: ConnSortKey;
  sortDir: SortDir;
  onToggleSort: (key: ConnSortKey) => void;
  onSelect: (id: string) => void;
  onClose: (id: string) => void;
}

export function ConnectionsMobileList({
  items,
  speeds,
  isActiveView,
  sortKey,
  sortDir,
  onToggleSort,
  onSelect,
  onClose,
}: ConnectionsMobileListProps) {
  return (
    <div className="px-3.5 pb-3.5 space-y-2.5">
      <div className="px-2.5 py-2 rounded-card bg-well flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
        <span className="text-2xs text-quiet shrink-0 whitespace-nowrap mr-0.5">排序</span>
        {SORT_ITEMS.map((item) => {
          const active = sortKey === item.key;
          return (
            <PillChip key={item.key} active={active} tone="ink" className="shrink-0" onClick={() => onToggleSort(item.key)}>
              <span>{item.label}</span>
              {active ? (
                sortDir === 'desc' ? (
                  <ArrowDown className="w-3 h-3" />
                ) : (
                  <ArrowUp className="w-3 h-3" />
                )
              ) : null}
            </PillChip>
          );
        })}
      </div>

      <div className="space-y-2">
        {items.map((conn) => {
          const hostDisplay =
            conn.metadata.sniffHost || conn.metadata.host || conn.metadata.destinationIP;
          const speed = speeds[conn.id];
          const hasSpeed =
            isActiveView && speed && (speed.downSpeed > 0 || speed.upSpeed > 0);
          return (
            <div
              key={conn.id}
              role="button"
              tabIndex={0}
              onClick={() => onSelect(conn.id)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  onSelect(conn.id);
                }
              }}
              className="mobile-list-card px-3.5 py-2.5 rounded-card bg-well hover:bg-well-hover/70 active:bg-well-hover space-y-1.5 cursor-pointer transition-colors"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0 flex-1">
                  <div className="mono text-xs font-medium text-ink truncate">
                    {hostDisplay}:{conn.metadata.destinationPort}
                  </div>
                  <div className="text-2xs text-quiet mono truncate mt-0.5">
                    {conn.metadata.sourceIP}
                    {conn.metadata.processPath
                      ? ` · ${conn.metadata.processPath.split('/').pop()}`
                      : ''}
                  </div>
                </div>
                {isActiveView ? (
                  <Button
                    size="icon-xs"
                    variant="ghost"
                    aria-label="断开连接"
                    onClick={(e) => {
                      e.stopPropagation();
                      onClose(conn.id);
                    }}
                    className="shrink-0 -mr-1 -mt-0.5"
                  >
                    <X className="w-3.5 h-3.5" />
                  </Button>
                ) : null}
              </div>

              <div className="flex items-center gap-1.5 flex-wrap">
                <Badge variant="tag" size="xs" tone="info" className="shrink-0">
                  {conn.metadata.network.toUpperCase()}
                </Badge>
                <Badge variant="tag" size="xs" tone="ok" className="shrink-0 max-w-[140px] truncate">
                  {conn.chains[0] || '-'}
                </Badge>
                <Badge variant="tag" size="xs" tone="mute" className="min-w-0 max-w-full truncate">
                  {conn.rulePayload ? `${conn.rule}:${conn.rulePayload}` : conn.rule}
                </Badge>
              </div>

              <div className="flex items-center justify-between gap-x-2 gap-y-0.5 flex-wrap text-2xs mono tabular">
                <span className={`whitespace-nowrap ${hasSpeed ? 'text-brand-ink font-medium' : 'text-quiet'}`}>
                  {hasSpeed
                    ? `↓${formatSpeed(speed.downSpeed)} / ↑${formatSpeed(speed.upSpeed)}`
                    : '--'}
                </span>
                <span className="text-ink-2 whitespace-nowrap">
                  ↓{formatBytes(conn.download)} · ↑{formatBytes(conn.upload)} ·{' '}
                  <span className="text-quiet">{formatDuration(conn.start)}</span>
                </span>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
