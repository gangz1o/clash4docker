import { ChevronDown, ChevronRight, Crosshair, Gauge, Pencil } from 'lucide-react';
import { memo, useEffect, useMemo, useRef, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { ProxyNodeTile } from '@/features/proxies/ProxyNodeTile';
import { protocolLabel, resolveProxyChain, stripLeadingDecorEmoji } from '@/lib/proxyMatcher';
import type { GroupItemSummary, ProxyItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

const INITIAL_BATCH = 80;

interface ProxyGroupCardProps {
  group: ProxyNode;
  allProxies: Record<string, ProxyNode>;
  editableProxyMap: Record<string, ProxyItemSummary>;
  editableGroup?: GroupItemSummary;
  customized?: boolean;
  isGlobalActive?: boolean;
  compact?: boolean;
  expanded: boolean;
  onToggleExpand: (groupName: string) => void;
  delays: Record<string, number>;
  testingNodes: Record<string, boolean>;
  testingGroup: boolean;
  search: string;
  sortByDelay: boolean;
  hideTimeout: boolean;
  onSelectNode: (groupName: string, nodeName: string) => void;
  onTestNode: (nodeName: string) => void;
  onTestGroup: (groupName: string) => void;
  onEditGroup?: (item: GroupItemSummary) => void;
  onEditNode?: (item: ProxyItemSummary) => void;
}

export const ProxyGroupCard = memo(function ProxyGroupCard({
  group,
  allProxies,
  editableProxyMap,
  editableGroup,
  customized,
  isGlobalActive,
  compact = false,
  expanded,
  onToggleExpand,
  delays,
  testingNodes,
  testingGroup,
  search,
  sortByDelay,
  hideTimeout,
  onSelectNode,
  onTestNode,
  onTestGroup,
  onEditGroup,
  onEditNode,
}: ProxyGroupCardProps) {
  const gridRef = useRef<HTMLDivElement | null>(null);
  const [visibleLimit, setVisibleLimit] = useState(INITIAL_BATCH);
  const [locatedNode, setLocatedNode] = useState('');
  const [pendingLocate, setPendingLocate] = useState(false);

  const selectable = group.type === 'Selector';
  const trimmedSearch = search.trim().toLowerCase();

  useEffect(() => {
    setVisibleLimit(INITIAL_BATCH);
  }, [trimmedSearch, hideTimeout]);

  const sorted = useMemo(() => {
    const raw = group.all ?? [];
    const filtered = raw.filter((name) => {
      if (trimmedSearch && !name.toLowerCase().includes(trimmedSearch)) return false;
      if (hideTimeout && name !== group.now) {
        const d =
          delays[name] !== undefined
            ? delays[name]
            : allProxies[name]?.history?.slice(-1)[0]?.delay;
        if (d === 0) return false;
      }
      return true;
    });

    if (!sortByDelay) return filtered;
    return [...filtered].sort((a, b) => {
      const da = delays[a] ?? allProxies[a]?.history?.slice(-1)[0]?.delay ?? 99999;
      const db = delays[b] ?? allProxies[b]?.history?.slice(-1)[0]?.delay ?? 99999;
      return (da <= 0 ? 99999 : da) - (db <= 0 ? 99999 : db);
    });
  }, [group.all, group.now, trimmedSearch, hideTimeout, sortByDelay, delays, allProxies]);

  useEffect(() => {
    if (!pendingLocate || !expanded || !group.now) return;
    const container = gridRef.current;
    if (!container) return;
    const target = Array.from(container.querySelectorAll<HTMLElement>('[data-node-name]')).find(
      (el) => el.dataset.nodeName === group.now,
    );
    if (target) {
      target.scrollIntoView({ behavior: 'smooth', block: 'center' });
      setLocatedNode(group.now);
      setPendingLocate(false);
      const timer = window.setTimeout(() => setLocatedNode(''), 1600);
      return () => window.clearTimeout(timer);
    }
    setPendingLocate(false);
  }, [pendingLocate, expanded, visibleLimit, group.now]);

  if (trimmedSearch && sorted.length === 0) return null;

  const groupLabel = stripLeadingDecorEmoji(group.name);
  const chain = resolveProxyChain(group.name, allProxies);
  const chainSummary =
    chain.length > 1 ? chain.slice(1).map(stripLeadingDecorEmoji).join(' → ') : '';
  const chainFull = chain.length > 1 ? chain.slice(1).join(' → ') : group.now ?? '';
  const visibleNodes = sorted.slice(0, visibleLimit);
  const remainingCount = sorted.length - visibleNodes.length;

  const handleLocateSelected = () => {
    if (!group.now) return;
    const idx = sorted.indexOf(group.now);
    if (idx >= visibleLimit) setVisibleLimit(idx + 20);
    if (!expanded) onToggleExpand(group.name);
    setPendingLocate(true);
  };

  return (
    <Card className={`proxy-group-card p-3.5 sm:p-4 ${isGlobalActive ? 'ring-2 ring-st-ai-dot/30' : ''}`}>
      <div className="flex flex-wrap items-center justify-between gap-2.5 sm:gap-3">
        <div className="flex items-center gap-2 min-w-0 flex-1">
          <Button
            size="icon-xs"
            variant="ghost"
            onClick={() => onToggleExpand(group.name)}
            aria-label={expanded ? `收起 ${groupLabel}` : `展开 ${groupLabel}`}
            aria-expanded={expanded}
            className="h-6 w-6 shrink-0"
          >
            {expanded ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
          </Button>
          <div className="shrink-0">
            <ProxyAvatar name={group.name} nodeType={group.type} size="sm" interactive />
          </div>
          <button
            type="button"
            onClick={() => onToggleExpand(group.name)}
            className="flex items-center gap-1.5 bg-transparent border-0 p-0 cursor-pointer text-left min-w-0 flex-1 flex-wrap"
          >
            <span className="text-md font-semibold tracking-[-0.015em] text-ink truncate max-w-full mr-0.5">
              {groupLabel}
            </span>
            <Badge variant="tag" size="xs" tone="mute">{protocolLabel(group.type)}</Badge>
            <Badge variant="tag" size="xs" tone="mute">{sorted.length}</Badge>
            {isGlobalActive ? <Badge variant="pill" size="xs" tone="ai" dot>全局生效</Badge> : null}
            {chainSummary ? (
              <Badge variant="pill" size="sm" tone="ok" dot tooltip={chainFull} className={compact ? 'max-w-[140px] sm:max-w-[200px]' : 'max-w-[180px] sm:max-w-[300px]'}>
                <span className="truncate">{chainSummary}</span>
              </Badge>
            ) : null}
            {customized ? <Badge variant="tag" size="xs" tone="ai">自定义</Badge> : null}
          </button>
        </div>

        <div className="flex items-center gap-1.5 ml-auto shrink-0">
          {group.now ? (
            <Button
              size="icon-sm"
              variant="ghost"
              tooltip="定位选中节点"
              aria-label="定位选中节点"
              onClick={handleLocateSelected}
            >
              <Crosshair className="w-3.5 h-3.5" />
            </Button>
          ) : null}
          {editableGroup && onEditGroup ? (
            <Button size="sm" variant="ghost" onClick={() => onEditGroup(editableGroup)}>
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
        <div className="@container">
          <div
            ref={gridRef}
            className={`grid grid-cols-1 @md:grid-cols-2 @3xl:grid-cols-3 @5xl:grid-cols-4 @7xl:grid-cols-5 ${
              compact ? 'gap-2 mt-3' : 'gap-2.5 mt-3.5'
            }`}
          >
            {visibleNodes.map((nodeName) => {
              const editableItem = editableProxyMap[nodeName];
              const subNode = allProxies[nodeName];
              const subChain = subNode?.now ? resolveProxyChain(nodeName, allProxies) : [];
              const resolvedLeaf = subChain.length > 1 ? subChain[subChain.length - 1] : undefined;
              return (
                <ProxyNodeTile
                  key={nodeName}
                  name={nodeName}
                  node={subNode}
                  selected={group.now === nodeName}
                  selectable={selectable}
                  delay={delays[nodeName]}
                  testing={Boolean(testingNodes[nodeName])}
                  groupTesting={testingGroup}
                  customized={editableItem?.customized}
                  resolvedLeaf={resolvedLeaf}
                  highlighted={locatedNode === nodeName}
                  onSelect={() => onSelectNode(group.name, nodeName)}
                  onTestDelay={() => onTestNode(nodeName)}
                  onEdit={editableItem && onEditNode ? () => onEditNode(editableItem) : undefined}
                />
              );
            })}
          </div>
          {remainingCount > 0 ? (
            <div className="mt-3 flex items-center justify-center gap-2">
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setVisibleLimit((n) => n + INITIAL_BATCH)}
              >
                更多（{remainingCount}）
              </Button>
              <Button size="sm" variant="ghost" onClick={() => setVisibleLimit(sorted.length)}>
                展开全部
              </Button>
            </div>
          ) : null}
        </div>
      ) : null}
    </Card>
  );
});
