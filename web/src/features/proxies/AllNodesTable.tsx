import { Pencil, RotateCcw } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { DelayPill } from '@/components/ui/DelayPill';
import { EmptyState } from '@/components/ui/EmptyState';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/Table';
import { AllNodesMobileList, type UnifiedNodeRow } from '@/features/proxies/AllNodesMobileList';
import { CHAIN_INTERNAL_PREFIX } from '@/features/proxies/proxyTestOpts';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { latestNodeHistoryDelay } from '@/lib/proxyHistory';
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
  testUrl?: string;
  testingNodes: Record<string, boolean>;
  deletedProxies: string[];
  search: string;
  canEdit: boolean;
  onTestNode: (name: string) => void;
  onEdit: (item: ProxyItemSummary) => void;
  onEditChain?: (chainId: string) => void;
  onRestoreDeleted: (name: string) => void;
}

export function AllNodesTable({
  proxies,
  allProxies,
  delays,
  testUrl,
  testingNodes,
  deletedProxies,
  search,
  canEdit,
  onTestNode,
  onEdit,
  onEditChain,
  onRestoreDeleted,
}: AllNodesTableProps) {
  const isDesktop = useMediaQuery('(min-width: 768px)', true);
  const [visibleLimit, setVisibleLimit] = useState(PAGE_SIZE);
  useEffect(() => setVisibleLimit(PAGE_SIZE), [search]);

  const rows = useMemo<UnifiedNodeRow[]>(() => {
    const map = new Map<string, UnifiedNodeRow>();
    for (const p of proxies) {
      if (p.chainRole === 'internal') continue;
      const rt = allProxies[p.name];
      map.set(p.name, {
        name: p.name,
        type: p.type || rt?.type || '',
        server: p.server,
        port: p.port,
        udp: rt?.udp,
        source: p.chainRole === 'exit' ? 'chain' : p.customized ? 'custom' : 'config',
        chainId: p.chainId,
        editable: p.chainRole === 'exit' ? undefined : p,
        runtime: rt,
      });
    }
    for (const rt of Object.values(allProxies)) {
      if (rt.name.startsWith(CHAIN_INTERNAL_PREFIX)) continue;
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
        title="无匹配节点"
        description="清空搜索词或点击右上角新增节点"
      />
    );
  }

  const visibleRows = filtered.slice(0, visibleLimit);
  const remaining = filtered.length - visibleRows.length;

  return (
    <div className="space-y-3">
      <Card className="p-3 sm:p-4">
        {!isDesktop ? (
          <AllNodesMobileList
            rows={visibleRows}
            totalCount={filtered.length}
            delays={delays}
            testUrl={testUrl}
            testingNodes={testingNodes}
            canEdit={canEdit}
            onTestNode={onTestNode}
            onEdit={onEdit}
            onEditChain={onEditChain}
          />
        ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>节点（{filtered.length}）</TableHead>
              <TableHead>协议</TableHead>
              <TableHead>地址</TableHead>
              <TableHead>延迟</TableHead>
              <TableHead>来源</TableHead>
              {canEdit ? <TableHead className="text-right">操作</TableHead> : null}
            </TableRow>
          </TableHeader>
          <TableBody>
            {visibleRows.map((item) => {
              const lastHist = latestNodeHistoryDelay(item.runtime, testUrl);
              const d = delays[item.name] !== undefined ? delays[item.name] : lastHist;
              const isTesting = Boolean(testingNodes[item.name]);

              return (
                <TableRow key={item.name}>
                  <TableCell className="font-medium text-ink">
                    <div className="flex items-center gap-2.5 min-w-0">
                      <ProxyAvatar name={item.name} nodeType={item.type} size="sm" interactive showTooltip={false} />
                      <span className="truncate">{stripLeadingDecorEmoji(item.name)}</span>
                    </div>
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center gap-1.5 flex-nowrap">
                      <Badge variant="tag" size="xs" tone={protocolBadgeTone(item.type)} className="shrink-0 whitespace-nowrap">{protocolLabel(item.type)}</Badge>
                      {item.udp ? <Badge variant="tag" size="xs" tone="mute" className="shrink-0 whitespace-nowrap">UDP</Badge> : null}
                    </div>
                  </TableCell>
                  <TableCell className="mono text-xs text-ink-2">{item.server ? `${item.server}:${item.port}` : '-'}</TableCell>
                  <TableCell>
                    <DelayPill delay={d} testing={isTesting} tooltip={false} onClick={() => onTestNode(item.name)} />
                  </TableCell>
                  <TableCell>
                    {item.source === 'chain' ? (
                      <Badge variant="tag" size="xs" tone="brand">链式</Badge>
                    ) : item.source === 'custom' ? (
                      <Badge variant="tag" size="xs" tone="ai">自定义</Badge>
                    ) : item.source === 'runtime' ? (
                      <Badge variant="tag" size="xs" tone="info">运行态</Badge>
                    ) : (
                      <Badge variant="tag" size="xs" tone="ok">订阅</Badge>
                    )}
                  </TableCell>
                  {canEdit ? (
                    <TableCell className="text-right">
                      {item.chainId && onEditChain ? (
                        <Button size="sm" variant="ghost" onClick={() => onEditChain(item.chainId!)}>
                          <Pencil className="w-3.5 h-3.5" />
                          编辑链路
                        </Button>
                      ) : item.editable ? (
                        <Button size="sm" variant="ghost" onClick={() => onEdit(item.editable!)}>
                          <Pencil className="w-3.5 h-3.5" />
                          编辑
                        </Button>
                      ) : (
                        <span className="text-2xs text-quiet">外部</span>
                      )}
                    </TableCell>
                  ) : null}
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
        )}
        {remaining > 0 ? (
          <div className="mt-3 pt-1 flex items-center justify-center gap-2 flex-nowrap">
            <Button size="sm" variant="secondary" className="shrink-0 whitespace-nowrap" onClick={() => setVisibleLimit((n) => n + PAGE_SIZE)}>
              加载更多（{remaining}）
            </Button>
            <Button size="sm" variant="ghost" className="shrink-0 whitespace-nowrap" onClick={() => setVisibleLimit(filtered.length)}>全部</Button>
          </div>
        ) : null}
      </Card>

      {canEdit && deletedProxies.length > 0 ? (
        <Card className="p-3.5 sm:p-4">
          <div className="text-xs font-medium text-ink-2 mb-2.5">已删除的节点</div>
          <div className="flex items-center gap-2 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
            {deletedProxies.map((name) => (
              <Button key={name} size="sm" variant="secondary" className="shrink-0 whitespace-nowrap" onClick={() => onRestoreDeleted(name)}>
                <RotateCcw className="w-3.5 h-3.5 shrink-0" />
                恢复 {name}
              </Button>
            ))}
          </div>
        </Card>
      ) : null}
    </div>
  );
}
