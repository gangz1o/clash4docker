import { Trash2 } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import type { ConnectionSpeed } from '@/hooks/useMihomoConnections';
import { formatBytes, formatDuration, formatSpeed } from '@/lib/format';
import type { ConnectionItem } from '@/types/mihomo';

interface ConnectionDetailDrawerProps {
  connection: ConnectionItem | null;
  speed?: ConnectionSpeed;
  closed?: boolean;
  onClose: () => void;
  onCloseConnection: (id: string) => void;
}

export function ConnectionDetailDrawer({
  connection,
  speed,
  closed = false,
  onClose,
  onCloseConnection,
}: ConnectionDetailDrawerProps) {
  if (!connection) return null;

  const meta = connection.metadata;
  const rows: [string, string][] = [
    ['目标主机', meta.host || meta.destinationIP || '-'],
    ...(meta.sniffHost ? ([['嗅探域名 (Sniff)', meta.sniffHost]] as [string, string][]) : []),
    ['目标 IP:端口', `${meta.destinationIP || '-'}:${meta.destinationPort || '-'}`],
    ['来源 IP:端口', `${meta.sourceIP || '-'}:${meta.sourcePort || '-'}`],
    ['协议 / 入站', `${meta.network.toUpperCase()} / ${meta.type}`],
    ...(meta.processPath ? ([['来源进程', meta.processPath]] as [string, string][]) : []),
    [
      '命中规则',
      connection.rulePayload ? `${connection.rule} (${connection.rulePayload})` : connection.rule,
    ],
    ['代理链路', [...connection.chains].reverse().join(' → ')],
    ...(!closed && speed
      ? ([['实时速率', `↓ ${formatSpeed(speed.downSpeed)} / ↑ ${formatSpeed(speed.upSpeed)}`]] as [
          string,
          string,
        ][])
      : []),
    ['上传 / 下载', `${formatBytes(connection.upload)} / ${formatBytes(connection.download)}`],
    ['持续时长', formatDuration(connection.start)],
    ['连接 ID', connection.id],
  ];

  return (
    <InspectorDrawer
      open={Boolean(connection)}
      title={meta.sniffHost || meta.host || meta.destinationIP || '连接详情'}
      subtitle={`${meta.network.toUpperCase()} · ${meta.type}${closed ? ' · 已关闭' : ' · 活跃'}`}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            关闭
          </Button>
          {!closed ? (
            <Button
              variant="danger"
              onClick={() => {
                onCloseConnection(connection.id);
                onClose();
              }}
            >
              <Trash2 className="w-3.5 h-3.5" />
              断开此连接
            </Button>
          ) : null}
        </>
      }
    >
      <div className="flex items-center gap-2">
        <Badge tone={closed ? 'mute' : 'ok'} dot>
          {closed ? '连接已关闭（历史快照）' : '实时追踪中'}
        </Badge>
      </div>
      <dl className="divide-y divide-line m-0">
        {rows.map(([k, v]) => (
          <div key={k} className="py-2.5 flex items-start justify-between gap-4">
            <dt className="text-xs text-quiet shrink-0">{k}</dt>
            <dd className="text-sm mono text-ink m-0 text-right break-all">{v}</dd>
          </div>
        ))}
      </dl>
    </InspectorDrawer>
  );
}
