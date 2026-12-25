import { Trash2 } from 'lucide-react';
import { Button } from '@/components/ui/Button';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { formatBytes, formatDuration } from '@/lib/format';
import type { ConnectionItem } from '@/types/mihomo';

interface ConnectionDetailDrawerProps {
  connection: ConnectionItem | null;
  onClose: () => void;
  onCloseConnection: (id: string) => void;
}

export function ConnectionDetailDrawer({
  connection,
  onClose,
  onCloseConnection,
}: ConnectionDetailDrawerProps) {
  if (!connection) return null;

  const meta = connection.metadata;
  const rows: [string, string][] = [
    ['目标主机', meta.host || meta.destinationIP || '-'],
    ['目标 IP:端口', `${meta.destinationIP || '-'}:${meta.destinationPort || '-'}`],
    ['来源 IP:端口', `${meta.sourceIP || '-'}:${meta.sourcePort || '-'}`],
    ['协议 / 入站', `${meta.network.toUpperCase()} / ${meta.type}`],
    ['命中规则', connection.rulePayload ? `${connection.rule} (${connection.rulePayload})` : connection.rule],
    ['代理链路', [...connection.chains].reverse().join(' → ')],
    ['上传 / 下载', `${formatBytes(connection.upload)} / ${formatBytes(connection.download)}`],
    ['持续时长', formatDuration(connection.start)],
    ['连接 ID', connection.id],
  ];

  return (
    <InspectorDrawer
      open={Boolean(connection)}
      title={meta.host || meta.destinationIP || '连接详情'}
      subtitle={`${meta.network.toUpperCase()} · ${meta.type}`}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            关闭
          </Button>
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
        </>
      }
    >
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
