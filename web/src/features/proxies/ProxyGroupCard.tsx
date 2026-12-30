import { memo, useEffect, useMemo, useRef, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { ProxyGroupHeader } from '@/features/proxies/ProxyGroupHeader';
import { ProxyNodeTile } from '@/features/proxies/ProxyNodeTile';
import { resolveChainDelay, resolveSelectedChainStatus } from '@/features/proxies/proxyDelay';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { resolveProxyChain, stripLeadingDecorEmoji } from '@/lib/proxyMatcher';
import type { GroupItemSummary, ProxyItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

const INITIAL_BATCH_DESKTOP = 80;
const INITIAL_BATCH_MOBILE = 40;
const MD_UP_QUERY = '(min-width: 768px)';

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
  const isDesktop = useMediaQuery(MD_UP_QUERY, true);
  const initialBatch = isDesktop ? INITIAL_BATCH_DESKTOP : INITIAL_BATCH_MOBILE;
  const initialBatchRef = useRef(initialBatch);
  initialBatchRef.current = initialBatch;
  const gridRef = useRef<HTMLDivElement | null>(null);
  const [visibleLimit, setVisibleLimit] = useState(initialBatch);
  const [locatedNode, setLocatedNode] = useState('');
  const [pendingLocate, setPendingLocate] = useState(false);

  const selectable = group.type === 'Selector';
  const trimmedSearch = search.trim().toLowerCase();

  useEffect(() => {
    setVisibleLimit(initialBatchRef.current);
  }, [trimmedSearch, hideTimeout]);

  useEffect(() => {
    // Never shrink a user-expanded list across 768px viewport flips.
    setVisibleLimit((prev) => Math.max(prev, initialBatch));
  }, [initialBatch]);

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
  const selectedStatus = resolveSelectedChainStatus(chain, allProxies, delays);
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
    <Card className={`proxy-group-card p-3 sm:p-4 ${isGlobalActive ? 'ring-2 ring-st-ai-dot/30' : ''}`}>
      <ProxyGroupHeader
        group={group}
        groupLabel={groupLabel}
        count={sorted.length}
        chainSummary={chainSummary}
        chainFull={chainFull}
        selectedStatus={selectedStatus}
        isGlobalActive={isGlobalActive}
        customized={customized}
        compact={compact}
        expanded={expanded}
        testingGroup={testingGroup}
        editableGroup={editableGroup}
        onToggleExpand={() => onToggleExpand(group.name)}
        onLocateSelected={handleLocateSelected}
        onTestGroup={() => onTestGroup(group.name)}
        onEditGroup={onEditGroup}
      />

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
              const subChain = subNode?.now ? resolveProxyChain(nodeName, allProxies) : undefined;
              const resolvedLeaf =
                subChain && subChain.length > 1 ? subChain[subChain.length - 1] : undefined;
              const tileDelay =
                delays[nodeName] !== undefined
                  ? delays[nodeName]
                  : subChain && subChain.length > 1
                    ? resolveChainDelay(subChain, allProxies, delays)
                    : undefined;
              return (
                <ProxyNodeTile
                  key={nodeName}
                  groupName={group.name}
                  name={nodeName}
                  node={subNode}
                  selected={group.now === nodeName}
                  selectable={selectable}
                  delay={tileDelay}
                  testing={Boolean(testingNodes[nodeName])}
                  groupTesting={testingGroup}
                  editableItem={editableItem}
                  resolvedLeaf={resolvedLeaf}
                  highlighted={locatedNode === nodeName}
                  onSelect={onSelectNode}
                  onTestDelay={onTestNode}
                  onEdit={onEditNode}
                />
              );
            })}
          </div>
          {remainingCount > 0 ? (
            <div className="mt-3 flex items-center justify-center gap-2 flex-nowrap">
              <Button size="sm" variant="secondary" className="shrink-0 whitespace-nowrap" onClick={() => setVisibleLimit((n) => n + initialBatch)}>
                更多（{remainingCount}）
              </Button>
              <Button size="sm" variant="ghost" className="shrink-0 whitespace-nowrap" onClick={() => setVisibleLimit(sorted.length)}>
                展开全部
              </Button>
            </div>
          ) : null}
        </div>
      ) : null}
    </Card>
  );
});
