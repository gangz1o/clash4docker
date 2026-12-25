import { ChevronDown, ChevronRight, Gauge, Pencil } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { ProxyNodeTile } from '@/features/proxies/ProxyNodeTile';
import { protocolLabel, stripLeadingDecorEmoji } from '@/lib/proxyMatcher';
import type { ProxyItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

interface ProxyGroupCardProps {
  group: ProxyNode;
  allProxies: Record<string, ProxyNode>;
  editableProxyMap: Record<string, ProxyItemSummary>;
  customized?: boolean;
  delays: Record<string, number>;
  testingNodes: Record<string, boolean>;
  testingGroup: boolean;
  search: string;
  sortByDelay: boolean;
  onSelectNode: (groupName: string, nodeName: string) => void;
  onTestNode: (nodeName: string) => void;
  onTestGroup: (groupName: string) => void;
  onEditGroup?: () => void;
  onEditNode?: (item: ProxyItemSummary) => void;
}

export function ProxyGroupCard({
  group,
  allProxies,
  editableProxyMap,
  customized,
  delays,
  testingNodes,
  testingGroup,
  search,
  sortByDelay,
  onSelectNode,
  onTestNode,
  onTestGroup,
  onEditGroup,
  onEditNode,
}: ProxyGroupCardProps) {
  const [expanded, setExpanded] = useState(true);
  const selectable = group.type === 'Selector';

  const candidates = (group.all ?? []).filter((name) =>
    search ? name.toLowerCase().includes(search.toLowerCase()) : true,
  );

  const sorted = sortByDelay
    ? [...candidates].sort((a, b) => {
        const da = delays[a] ?? allProxies[a]?.history?.slice(-1)[0]?.delay ?? 99999;
        const db = delays[b] ?? allProxies[b]?.history?.slice(-1)[0]?.delay ?? 99999;
        return (da <= 0 ? 99999 : da) - (db <= 0 ? 99999 : db);
      })
    : candidates;

  const groupLabel = stripLeadingDecorEmoji(group.name);
  const nowLabel = group.now ? stripLeadingDecorEmoji(group.now) : '';

  return (
    <Card className="proxy-group-card p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2 min-w-0 flex-wrap">
          <button
            type="button"
            onClick={() => setExpanded((v) => !v)}
            aria-label={expanded ? `收起 ${groupLabel}` : `展开 ${groupLabel}`}
            className="text-quiet hover:text-ink inline-flex items-center shrink-0 bg-transparent border-0 p-0 cursor-pointer"
          >
            {expanded ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
          </button>
          <ProxyAvatar name={group.name} nodeType={group.type} size="sm" interactive />
          <button
            type="button"
            onClick={() => setExpanded((v) => !v)}
            className="flex items-center gap-2 bg-transparent border-0 p-0 cursor-pointer text-left min-w-0 flex-wrap"
          >
            <span className="text-md font-semibold tracking-[-0.015em] text-ink truncate">
              {groupLabel}
            </span>
            <span className="text-xs text-quiet mono tabular">
              {protocolLabel(group.type)} · {sorted.length}
            </span>
            {group.now ? (
              <Badge tone="ok" dot title={group.now} className="max-w-[240px]">
                <span className="truncate">{nowLabel}</span>
              </Badge>
            ) : null}
            {customized ? <Badge tone="ai">已自定义</Badge> : null}
          </button>
        </div>

        <div className="flex items-center gap-1.5">
          {onEditGroup ? (
            <Button size="sm" variant="ghost" onClick={onEditGroup}>
              <Pencil className="w-3.5 h-3.5" />
              编辑
            </Button>
          ) : null}
          <Button
            size="sm"
            variant="secondary"
            disabled={testingGroup}
            onClick={() => onTestGroup(group.name)}
          >
            <Gauge className={`w-3.5 h-3.5 ${testingGroup ? 'animate-spin' : ''}`} />
            {testingGroup ? '测速中...' : '测速'}
          </Button>
        </div>
      </div>

      {expanded ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-2.5 mt-3.5">
          {sorted.map((nodeName) => {
            const editableItem = editableProxyMap[nodeName];
            return (
              <ProxyNodeTile
                key={nodeName}
                name={nodeName}
                node={allProxies[nodeName]}
                selected={group.now === nodeName}
                selectable={selectable}
                delay={delays[nodeName]}
                testing={Boolean(testingNodes[nodeName])}
                customized={editableItem?.customized}
                onSelect={() => onSelectNode(group.name, nodeName)}
                onTestDelay={() => onTestNode(nodeName)}
                onEdit={editableItem && onEditNode ? () => onEditNode(editableItem) : undefined}
              />
            );
          })}
        </div>
      ) : null}
    </Card>
  );
}
