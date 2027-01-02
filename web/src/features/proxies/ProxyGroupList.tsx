import { useMemo } from 'react';
import { ProxyGroupCard } from '@/features/proxies/ProxyGroupCard';
import { buildBuiltinGlobalSummary } from '@/features/proxies/groupMeta';
import { resolveTileDelay } from '@/features/proxies/proxyDelay';
import type { GroupColumns } from '@/features/proxies/proxyTestOpts';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import type { GroupItemSummary, ProxyItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

interface ProxyGroupListProps {
  groups: ProxyNode[];
  allProxies: Record<string, ProxyNode>;
  editableGroupMap: Record<string, GroupItemSummary>;
  editableProxyMap: Record<string, ProxyItemSummary>;
  canEdit: boolean;
  isGlobalMode: boolean;
  columns: GroupColumns;
  isGroupExpanded: (name: string, idx: number) => boolean;
  onToggleExpand: (name: string) => void;
  delays: Record<string, number>;
  testUrl?: string;
  testingNodes: Record<string, boolean>;
  testingGroups: Record<string, boolean>;
  search: string;
  sortByDelay: boolean;
  hideTimeout: boolean;
  onSelectNode: (groupName: string, nodeName: string) => void;
  onTestNode: (nodeName: string) => void;
  onTestGroup: (groupName: string) => void;
  onEditGroup?: (item: GroupItemSummary) => void;
  onEditNode?: (item: ProxyItemSummary) => void;
}

const TWO_COL_QUERY = '(min-width: 1280px)';

function hasVisibleSearchMatch(
  group: ProxyNode,
  allProxies: Record<string, ProxyNode>,
  delays: Record<string, number>,
  trimmedSearch: string,
  hideTimeout: boolean,
  testUrl?: string,
): boolean {
  if (!trimmedSearch) return true;
  return (group.all ?? []).some((name) => {
    if (!name.toLowerCase().includes(trimmedSearch)) return false;
    if (hideTimeout && name !== group.now) {
      const d = resolveTileDelay(name, allProxies, delays, testUrl);
      if (d === 0) return false;
    }
    return true;
  });
}

export function ProxyGroupList({
  groups,
  allProxies,
  editableGroupMap,
  editableProxyMap,
  canEdit,
  isGlobalMode,
  columns,
  isGroupExpanded,
  onToggleExpand,
  delays,
  testUrl,
  testingNodes,
  testingGroups,
  search,
  sortByDelay,
  hideTimeout,
  onSelectNode,
  onTestNode,
  onTestGroup,
  onEditGroup,
  onEditNode,
}: ProxyGroupListProps) {
  const isWide = useMediaQuery(TWO_COL_QUERY, true);
  const trimmedSearch = search.trim().toLowerCase();

  const visibleEntries = useMemo(
    () =>
      groups
        .map((group, idx) => ({ group, idx }))
        .filter(({ group }) =>
          hasVisibleSearchMatch(group, allProxies, delays, trimmedSearch, hideTimeout, testUrl),
        ),
    [groups, allProxies, delays, trimmedSearch, hideTimeout, testUrl],
  );

  const useTwoCols = columns === 2 && isWide && visibleEntries.length > 1;

  const globalGroupNode = useMemo(
    () => (canEdit && !editableGroupMap.GLOBAL ? groups.find((g) => g.name === 'GLOBAL') : undefined),
    [canEdit, editableGroupMap.GLOBAL, groups],
  );
  const builtinGlobalSummary = useMemo(
    () => (globalGroupNode ? buildBuiltinGlobalSummary(globalGroupNode) : undefined),
    [globalGroupNode],
  );

  const renderCard = ({ group, idx }: { group: ProxyNode; idx: number }) => {
    const gMeta = editableGroupMap[group.name] ?? (group.name === 'GLOBAL' ? builtinGlobalSummary : undefined);
    return (
      <ProxyGroupCard
        key={group.name}
        group={group}
        allProxies={allProxies}
        editableProxyMap={editableProxyMap}
        editableGroup={canEdit ? gMeta : undefined}
        customized={gMeta?.customized}
        isGlobalActive={group.name === 'GLOBAL' && isGlobalMode}
        compact={useTwoCols}
        expanded={isGroupExpanded(group.name, idx)}
        onToggleExpand={onToggleExpand}
        delays={delays}
        testUrl={testUrl}
        testingNodes={testingNodes}
        testingGroup={Boolean(testingGroups[group.name])}
        search={search}
        sortByDelay={sortByDelay}
        hideTimeout={hideTimeout}
        onSelectNode={onSelectNode}
        onTestNode={onTestNode}
        onTestGroup={onTestGroup}
        onEditGroup={canEdit ? onEditGroup : undefined}
        onEditNode={onEditNode}
      />
    );
  };

  if (!useTwoCols) {
    return <div className="space-y-3">{visibleEntries.map(renderCard)}</div>;
  }

  const leftCol = visibleEntries.filter((_, i) => i % 2 === 0);
  const rightCol = visibleEntries.filter((_, i) => i % 2 === 1);

  return (
    <div className="grid grid-cols-2 gap-3 items-start">
      <div className="space-y-3 min-w-0">{leftCol.map(renderCard)}</div>
      <div className="space-y-3 min-w-0">{rightCol.map(renderCard)}</div>
    </div>
  );
}
