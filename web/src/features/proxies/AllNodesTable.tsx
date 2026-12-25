import { Loader2, Pencil, RotateCcw } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { protocolBadgeTone, protocolLabel, stripLeadingDecorEmoji } from '@/lib/proxyMatcher';
import type { ProxyItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

const PAGE_SIZE = 80;
const SKIP_TYPES = new Set(['Selector', 'URLTest', 'Fallback', 'LoadBalance', 'Smart', 'Direct', 'Reject', 'RejectDrop', 'Pass', 'Compatible']);
const SKIP_NAMES = new Set(['DIRECT', 'REJECT', 'REJECT-DROP', 'PASS', 'COMPATIBLE', 'GLOBAL']);

interface AllNodesTableProps {
  proxies: ProxyItemSummary[];
  allProxies: Record<string, ProxyNode>;
  delays: Record<string, number>;
  testingNodes: Record<string, boolean>;
  deletedProxies: string[];
  search: string;
  canEdit: boolean;
  onTestNode: (name: string) => void;
  onEdit: (item: ProxyItemSummary) => void;
  onRestoreDeleted: (name: string) => void;
}

interface UnifiedRow {
  name: string;
  type: string;
  server: string;
  port: number;
  udp?: boolean;
  source: 'custom' | 'config' | 'runtime';
  editable?: ProxyItemSummary;
  runtime?: ProxyNode;
}

export function AllNodesTable({
  proxies,
  allProxies,
  delays,
  testingNodes,
  deletedProxies,
  search,
  canEdit,
  onTestNode,
  onEdit,
  onRestoreDeleted,
}: AllNodesTableProps) {
  const [visibleLimit, setVisibleLimit] = useState(PAGE_SIZE);
  useEffect(() => setVisibleLimit(PAGE_SIZE), [search]);

  const rows = useMemo<UnifiedRow[]>(() => {
    const map = new Map<string, UnifiedRow>();
    for (const p of proxies) {
      const rt = allProxies[p.name];
      map.set(p.name, {
        name: p.name,
        type: p.type || rt?.type || '',
        server: p.server,
        port: p.port,
        udp: rt?.udp,
        source: p.customized ? 'custom' : 'config',
        editable: p,
        runtime: rt,
      });
    }
    for (const rt of Object.values(allProxies)) {
      if (map.has(rt.name) || SKIP_NAMES.has(rt.name) || SKIP_TYPES.has(rt.type)) continue;
      if (Array.isArray(rt.all) && rt.all.length > 0) continue;
      map.set(rt.name, { name: rt.name, type: rt.type, server: '', port: 0, udp: rt.udp, source: 'runtime', runtime: rt });
    }
    return Array.from(map.values());
  }, [proxies, allProxies]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return rows;
    return rows.filter((p) => p.name.toLowerCase().includes(q) || p.server.toLowerCase().includes(q) || p.type.toLowerCase().includes(q));
  }, [rows, search]);

  if (filtered.length === 0 && deletedProxies.length === 0) {
    return (
      <EmptyState
        title="没有匹配的节点"
        description="未找到符合搜索条件的节点，可清空搜索词或点击右上角「新增节点」。"
      />
    );
  }

  const visibleRows = filtered.slice(0, visibleLimit);
  const remaining = filtered.length - visibleRows.length;

  return (
    <div className="space-y-3">
      <Card className="p-0 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>节点名称（{filtered.length}）</th>
                <th>协议</th>
                <th>服务器与端口</th>
                <th>延迟</th>
                <th>状态</th>
                {canEdit ? <th className="text-right">操作</th> : null}
              </tr>
            </thead>
            <tbody>
              {visibleRows.map((item) => {
                const lastHist = item.runtime?.history?.slice(-1)[0]?.delay;
                const d = delays[item.name] !== undefined ? delays[item.name] : lastHist;
                const isTesting = Boolean(testingNodes[item.name]);
                const delayCls = isTesting
                  ? 'is-testing'
                  : d !== undefined && d > 0
                    ? d < 260 ? 'is-fast' : d < 450 ? 'is-warn' : 'is-err'
                    : d === 0 ? 'is-err' : 'is-idle';

                return (
                  <tr key={item.name}>
                    <td className="font-medium text-ink">
                      <div className="flex items-center gap-2.5 min-w-0">
                        <ProxyAvatar name={item.name} nodeType={item.type} size="sm" interactive />
                        <span className="truncate" title={item.name}>{stripLeadingDecorEmoji(item.name)}</span>
                      </div>
                    </td>
                    <td>
                      <div className="flex items-center gap-1.5">
                        <Badge variant="tag" size="xs" tone={protocolBadgeTone(item.type)}>{protocolLabel(item.type)}</Badge>
                        {item.udp ? <Badge variant="tag" size="xs" tone="mute">UDP</Badge> : null}
                      </div>
                    </td>
                    <td className="mono text-xs text-ink-2">{item.server ? `${item.server}:${item.port}` : '-'}</td>
                    <td>
                      <button type="button" onClick={() => onTestNode(item.name)} className={`delay-pill ${delayCls}`} title="点击测速">
                        {isTesting ? (
                          <><Loader2 className="w-3 h-3 animate-spin" />测速中</>
                        ) : d !== undefined && d > 0 ? (
                          <><span className="delay-dot" />{d} ms</>
                        ) : d === 0 ? (
                          <><span className="delay-dot" />超时</>
                        ) : (
                          <span>测速</span>
                        )}
                      </button>
                    </td>
                    <td>
                      {item.source === 'custom' ? (
                        <Badge variant="tag" size="xs" tone="ai">已自定义</Badge>
                      ) : item.source === 'runtime' ? (
                        <Badge variant="tag" size="xs" tone="info">Provider / 运行态</Badge>
                      ) : (
                        <Badge variant="tag" size="xs" tone="ok">订阅默认</Badge>
                      )}
                    </td>
                    {canEdit ? (
                      <td className="text-right">
                        {item.editable ? (
                          <Button size="sm" variant="ghost" onClick={() => onEdit(item.editable!)}>
                            <Pencil className="w-3.5 h-3.5" />
                            编辑
                          </Button>
                        ) : (
                          <span className="text-2xs text-quiet">外部托管</span>
                        )}
                      </td>
                    ) : null}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        {remaining > 0 ? (
          <div className="px-4 py-3 border-t border-line flex items-center justify-center gap-2">
            <Button size="sm" variant="secondary" onClick={() => setVisibleLimit((n) => n + PAGE_SIZE)}>
              加载更多（剩余 {remaining} 个）
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setVisibleLimit(filtered.length)}>显示全部</Button>
          </div>
        ) : null}
      </Card>

      {canEdit && deletedProxies.length > 0 ? (
        <Card className="p-4">
          <div className="text-xs font-medium text-ink-2 mb-2">已隐藏 / 删除的订阅节点（可随时恢复）</div>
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
