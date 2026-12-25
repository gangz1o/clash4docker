import { Pencil, RotateCcw } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { ProtocolTag, ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { stripLeadingDecorEmoji } from '@/lib/proxyMatcher';
import type { ProxyItemSummary } from '@/types/glash';

interface AllNodesTableProps {
  proxies: ProxyItemSummary[];
  deletedProxies: string[];
  search: string;
  canEdit: boolean;
  onEdit: (item: ProxyItemSummary) => void;
  onRestoreDeleted: (name: string) => void;
}

export function AllNodesTable({
  proxies,
  deletedProxies,
  search,
  canEdit,
  onEdit,
  onRestoreDeleted,
}: AllNodesTableProps) {
  const filtered = proxies.filter((p) => {
    if (!search) return true;
    const q = search.toLowerCase();
    return (
      p.name.toLowerCase().includes(q) ||
      p.server.toLowerCase().includes(q) ||
      p.type.toLowerCase().includes(q)
    );
  });

  if (filtered.length === 0 && deletedProxies.length === 0) {
    return (
      <EmptyState
        title="没有匹配的节点"
        description="如果是通过外部 proxy-providers 拉取的节点，请前往「策略组」视图查看或直接点击右上角「新增节点」。"
      />
    );
  }

  return (
    <div className="space-y-3">
      <Card className="p-0 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>节点名称</th>
                <th>协议</th>
                <th>服务器与端口</th>
                <th>状态</th>
                {canEdit ? <th className="text-right">操作</th> : null}
              </tr>
            </thead>
            <tbody>
              {filtered.map((item) => (
                <tr key={item.name}>
                  <td className="font-medium text-ink">
                    <div className="flex items-center gap-2.5 min-w-0">
                      <ProxyAvatar name={item.name} nodeType={item.type} size="sm" interactive />
                      <span className="truncate" title={item.name}>
                        {stripLeadingDecorEmoji(item.name)}
                      </span>
                    </div>
                  </td>
                  <td>
                    <ProtocolTag type={item.type} />
                  </td>
                  <td className="mono text-xs text-ink-2">
                    {item.server ? `${item.server}:${item.port}` : '-'}
                  </td>
                  <td>
                    {item.customized ? <Badge tone="ai">已自定义</Badge> : <Badge tone="ok">订阅默认</Badge>}
                  </td>
                  {canEdit ? (
                    <td className="text-right">
                      <Button size="sm" variant="ghost" onClick={() => onEdit(item)}>
                        <Pencil className="w-3.5 h-3.5" />
                        编辑
                      </Button>
                    </td>
                  ) : null}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      {canEdit && deletedProxies.length > 0 ? (
        <Card className="p-4">
          <div className="text-xs font-medium text-ink-2 mb-2">
            已隐藏 / 删除的订阅节点（可随时恢复）
          </div>
          <div className="flex flex-wrap gap-2">
            {deletedProxies.map((name) => (
              <Button key={name} size="sm" variant="secondary" onClick={() => onRestoreDeleted(name)}>
                <RotateCcw className="w-3.5 h-3.5" />
                恢复 {name}
              </Button>
            ))}
          </div>
        </Card>
      ) : null}
    </div>
  );
}
