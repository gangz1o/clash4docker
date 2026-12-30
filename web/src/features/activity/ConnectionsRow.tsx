import { X } from 'lucide-react';
import { memo } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import type { ConnectionSpeed } from '@/hooks/useMihomoConnections';
import { formatBytes, formatDuration, formatSpeed } from '@/lib/format';
import type { ConnectionItem } from '@/types/mihomo';

interface ConnectionsRowProps {
  conn: ConnectionItem;
  speed?: ConnectionSpeed;
  isActiveView: boolean;
  onSelect: (id: string) => void;
  onClose: (id: string) => void;
}

export const ConnectionsRow = memo(function ConnectionsRow({
  conn,
  speed,
  isActiveView,
  onSelect,
  onClose,
}: ConnectionsRowProps) {
  const hostDisplay = conn.metadata.sniffHost || conn.metadata.host || conn.metadata.destinationIP;
  return (
    <tr className="cursor-pointer" onClick={() => onSelect(conn.id)}>
      <td className="max-w-[260px]">
        <div className="mono text-sm truncate text-ink">
          {hostDisplay}:{conn.metadata.destinationPort}
        </div>
        <div className="text-2xs text-quiet mono truncate">
          {conn.metadata.network.toUpperCase()} · {conn.metadata.sourceIP}
          {conn.metadata.processPath ? ` · ${conn.metadata.processPath.split('/').pop()}` : ''}
        </div>
      </td>
      <td className="text-sm text-ink-2 max-w-[180px] truncate">{conn.chains[0] || '-'}</td>
      <td className="max-w-[180px]">
        <Badge variant="tag" size="xs" tone="mute" className="max-w-full truncate">
          {conn.rulePayload ? `${conn.rule}:${conn.rulePayload}` : conn.rule}
        </Badge>
      </td>
      <td className="mono text-right text-xs whitespace-nowrap">
        {isActiveView && speed && (speed.downSpeed > 0 || speed.upSpeed > 0) ? (
          <span className="text-brand-ink">
            ↓{formatSpeed(speed.downSpeed)} / ↑{formatSpeed(speed.upSpeed)}
          </span>
        ) : (
          <span className="text-quiet">--</span>
        )}
      </td>
      <td className="mono text-right text-xs whitespace-nowrap">
        {formatBytes(conn.download)} / {formatBytes(conn.upload)}
      </td>
      <td className="mono text-right text-xs text-quiet">{formatDuration(conn.start)}</td>
      {isActiveView ? (
        <td className="text-right" onClick={(e) => e.stopPropagation()}>
          <Button size="sm" variant="ghost" aria-label="断开连接" onClick={() => onClose(conn.id)}>
            <X className="w-3.5 h-3.5" />
          </Button>
        </td>
      ) : null}
    </tr>
  );
});
