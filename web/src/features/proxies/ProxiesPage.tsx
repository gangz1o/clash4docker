import { FolderPlus, Link2, Plus, RefreshCw, RotateCcw } from 'lucide-react';
import { Suspense, lazy, useCallback, useDeferredValue, useEffect, useMemo, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { PageHeader } from '@/components/ui/PageHeader';
import { useAppSession } from '@/context/AppSessionContext';
import { AllNodesTable } from '@/features/proxies/AllNodesTable';
import { AutoSwitchPanel } from '@/features/proxies/AutoSwitchPanel';
import { ChainsPanel } from '@/features/proxies/ChainsPanel';
import { GroupEditorDrawer } from '@/features/proxies/GroupEditorDrawer';
import { NodeEditorDrawer } from '@/features/proxies/NodeEditorDrawer';
import { ProxiesToolbar, type ProxiesViewMode } from '@/features/proxies/ProxiesToolbar';
import { ProxyGroupList } from '@/features/proxies/ProxyGroupList';
import { ProxyProvidersPanel } from '@/features/proxies/ProxyProvidersPanel';
import {
  loadExpandedMap, loadGroupColumns, saveExpandedMap, saveGroupColumns, type GroupColumns,
} from '@/features/proxies/proxyTestOpts';
import { useProxiesData } from '@/features/proxies/useProxiesData';
import { usePersistedSearch } from '@/hooks/usePersistedState';
import type { ProxyChain } from '@/types/chains';
import type { GroupItemSummary, ProxyItemSummary } from '@/types/glash';

const LazyChainEditorDrawer = lazy(() =>
  import('@/features/proxies/ChainEditorDrawer').then((m) => ({ default: m.ChainEditorDrawer })),
);

const REMOTE_VIEW_OPTIONS: { value: ProxiesViewMode; label: string }[] = [
  { value: 'groups', label: '策略组' },
  { value: 'nodes', label: '全部节点' },
];

export function ProxiesPage() {
  const { activeBackendId, overview, mihomoConfig } = useAppSession();
  const [view, setView] = useState<ProxiesViewMode>('groups');
  const [search, setSearch] = usePersistedSearch('glash-search-proxies');
  const deferredSearch = useDeferredValue(search);
  const [sortByDelay, setSortByDelay] = useState(false);
  const [hideTimeout, setHideTimeout] = useState(false);
  const [groupColumns, setGroupColumns] = useState<GroupColumns>(loadGroupColumns);
  const [expandedMap, setExpandedMap] = useState<Record<string, boolean>>(loadExpandedMap);
  const [nodeDrawer, setNodeDrawer] = useState<{ open: boolean; item: ProxyItemSummary | null }>({ open: false, item: null });
  const [groupDrawer, setGroupDrawer] = useState<{ open: boolean; item: GroupItemSummary | null }>({ open: false, item: null });
  const [chainDrawer, setChainDrawer] = useState<{ open: boolean; item: ProxyChain | null; mounted?: boolean }>({ open: false, item: null });
  const openChainDrawer = useCallback((item: ProxyChain | null) => setChainDrawer({ open: true, item, mounted: true }), []);

  const isLocal = activeBackendId === 'local';
  const canEdit = isLocal && !overview?.readOnly;
  const data = useProxiesData(activeBackendId, mihomoConfig?.mode);

  const selectorGroups = useMemo(() => data.groups.filter((g) => g.type === 'Selector').map((g) => g.name), [data.groups]);
  const groupMembersMap = useMemo(() => {
    const map: Record<string, string[]> = {};
    for (const g of data.groups) map[g.name] = g.all ?? [];
    return map;
  }, [data.groups]);

  const localViewOptions = useMemo<{ value: ProxiesViewMode; label: string }[]>(
    () => [
      { value: 'groups', label: '策略组' },
      { value: 'nodes', label: '全部节点' },
      { value: 'chains', label: data.chains.length > 0 ? `链式代理 (${data.chains.length})` : '链式代理' },
      { value: 'autoswitch', label: '智能选路' },
    ],
    [data.chains.length],
  );
  const viewOptions = isLocal ? localViewOptions : REMOTE_VIEW_OPTIONS;
  const effectiveView: ProxiesViewMode = !isLocal && (view === 'autoswitch' || view === 'chains') ? 'groups' : view;

  const isGroupExpanded = useCallback(
    (name: string, idx: number) => {
      if (deferredSearch.trim()) return true;
      if (name === 'GLOBAL' && data.isGlobalMode && expandedMap[name] === undefined) return true;
      return expandedMap[name] !== undefined ? expandedMap[name] : idx === 0;
    },
    [expandedMap, deferredSearch, data.isGlobalMode],
  );

  const handleToggleExpand = useCallback(
    (name: string) => {
      setExpandedMap((prev) => {
        const idx = data.groups.findIndex((g) => g.name === name);
        const current = prev[name] !== undefined ? prev[name] : idx === 0 || (name === 'GLOBAL' && data.isGlobalMode);
        const next = { ...prev, [name]: !current };
        saveExpandedMap(next);
        return next;
      });
    },
    [data.groups, data.isGlobalMode],
  );

  const allExpanded = useMemo(
    () => data.groups.length > 0 && data.groups.every((g, idx) => isGroupExpanded(g.name, idx)),
    [data.groups, isGroupExpanded],
  );

  const handleToggleExpandAll = useCallback(() => {
    const target = !allExpanded;
    const next: Record<string, boolean> = {};
    for (const g of data.groups) next[g.name] = target;
    setExpandedMap(next);
    saveExpandedMap(next);
  }, [allExpanded, data.groups]);

  const handleToggleGroupColumns = useCallback(() => {
    setGroupColumns((prev) => {
      const next: GroupColumns = prev === 2 ? 1 : 2;
      saveGroupColumns(next);
      return next;
    });
  }, []);

  useEffect(() => {
    if (data.isGlobalMode) {
      setExpandedMap((prev) => (prev.GLOBAL === true ? prev : { ...prev, GLOBAL: true }));
    }
  }, [data.isGlobalMode]);

  const handleEditChainById = useCallback((chainId: string) => {
    const found = data.chains.find((c) => c.chain.id === chainId);
    if (found) openChainDrawer(found.chain);
  }, [data.chains, openChainDrawer]);

  const handleEditNode = useCallback((item: ProxyItemSummary) => {
    if (item.chainId) { handleEditChainById(item.chainId); return; }
    setNodeDrawer({ open: true, item });
  }, [handleEditChainById]);

  const handleEditGroup = useCallback((item: GroupItemSummary) => {
    setGroupDrawer({ open: true, item });
  }, []);

  const emptyEditMap = useMemo<Record<string, ProxyItemSummary>>(() => ({}), []);
  const visibleNodeCount = useMemo(
    () => data.inventory.proxies.filter((p) => p.chainRole !== 'internal').length,
    [data.inventory.proxies],
  );

  return (
    <div className="space-y-4">
      <PageHeader
        title="代理节点"
        subtitle={`${visibleNodeCount} 节点 · ${data.groups.length} 策略组${data.chains.length > 0 ? ` · ${data.chains.length} 链路` : ''}`}
        actions={
          <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap overflow-x-auto no-scrollbar max-w-full">
            {canEdit ? (
              effectiveView === 'chains' ? (
                <Button size="sm" variant="primary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" onClick={() => openChainDrawer(null)}>
                  <Link2 className="w-3.5 h-3.5 shrink-0" />
                  新增链路
                </Button>
              ) : (
                <>
                  <Button size="sm" variant="primary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" onClick={() => setNodeDrawer({ open: true, item: null })}>
                    <Plus className="w-3.5 h-3.5 shrink-0" />
                    新增节点
                  </Button>
                  <Button size="sm" variant="secondary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" onClick={() => openChainDrawer(null)}>
                    <Link2 className="w-3.5 h-3.5 shrink-0" />
                    链式代理
                  </Button>
                  <Button size="sm" variant="secondary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" onClick={() => setGroupDrawer({ open: true, item: null })}>
                    <FolderPlus className="w-3.5 h-3.5 shrink-0" />
                    新增组
                  </Button>
                </>
              )
            ) : null}
            <Button size="sm" variant="secondary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" onClick={() => void data.loadData()} disabled={data.loading}>
              <RefreshCw className={`w-3.5 h-3.5 shrink-0 ${data.loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
          </div>
        }
      />

      <ProxiesToolbar
        viewOptions={viewOptions} effectiveView={effectiveView} onChangeView={setView}
        search={search} onChangeSearch={setSearch} sortByDelay={sortByDelay} onToggleSort={() => setSortByDelay((v) => !v)}
        hideTimeout={hideTimeout} onToggleHideTimeout={() => setHideTimeout((v) => !v)}
        allExpanded={allExpanded} onToggleExpandAll={handleToggleExpandAll}
        groupColumns={groupColumns} onToggleGroupColumns={handleToggleGroupColumns}
        testingAll={data.testingAll} onTestAllGroups={() => void data.testAllGroups(data.groups.map((g) => g.name))}
        testOpts={data.testOpts} onChangeTestOpts={data.setTestOpts}
      />

      {effectiveView === 'autoswitch' ? (
        <AutoSwitchPanel
          backendId={activeBackendId} selectorGroups={selectorGroups} groupMembersMap={groupMembersMap}
          readOnly={Boolean(overview?.readOnly)} onSwitched={data.loadData}
        />
      ) : effectiveView === 'chains' ? (
        <ChainsPanel
          chains={data.chains} allProxies={data.proxies} delays={data.delays} testUrl={data.testOpts.url} testingNodes={data.testingNodes}
          canEdit={canEdit} onCreate={() => openChainDrawer(null)}
          onEdit={(chain) => openChainDrawer(chain)}
          onTestNode={(name) => void data.testNode(name)} onUpdated={data.applyChainsResult}
        />
      ) : effectiveView === 'nodes' ? (
        <AllNodesTable
          proxies={data.inventory.proxies} allProxies={data.proxies} delays={data.delays} testUrl={data.testOpts.url}
          testingNodes={data.testingNodes} deletedProxies={data.inventory.deletedProxies}
          search={deferredSearch} canEdit={canEdit} onTestNode={(name) => void data.testNode(name)}
          onEdit={handleEditNode} onEditChain={handleEditChainById}
          onRestoreDeleted={(name) => void data.restoreDeletedProxy(name)}
        />
      ) : (
        <>
          {!data.loading && data.groups.length === 0 ? (
            <EmptyState title="暂无策略组" description="当前配置未包含 proxy-groups" />
          ) : null}
          <ProxyGroupList
            groups={data.groups} allProxies={data.proxies}
            editableGroupMap={data.editableGroupMap}
            editableProxyMap={canEdit ? data.editableProxyMap : emptyEditMap}
            canEdit={canEdit} isGlobalMode={data.isGlobalMode} columns={groupColumns}
            isGroupExpanded={isGroupExpanded} onToggleExpand={handleToggleExpand}
            delays={data.delays} testUrl={data.testOpts.url} testingNodes={data.testingNodes} testingGroups={data.testingGroups}
            search={deferredSearch} sortByDelay={sortByDelay} hideTimeout={hideTimeout}
            onSelectNode={data.selectNode} onTestNode={data.testNode} onTestGroup={data.testGroup}
            onEditGroup={canEdit ? handleEditGroup : undefined}
            onEditNode={canEdit ? handleEditNode : undefined}
          />

          {canEdit && data.inventory.deletedGroups.length > 0 ? (
            <Card className="p-3.5 sm:p-4">
              <div className="text-xs font-medium text-ink-2 mb-2.5">已删除的策略组</div>
              <div className="flex items-center gap-2 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
                {data.inventory.deletedGroups.map((name) => (
                  <Button key={name} size="sm" variant="secondary" className="shrink-0 whitespace-nowrap" onClick={() => void data.restoreDeletedGroup(name)}>
                    <RotateCcw className="w-3.5 h-3.5 shrink-0" />
                    恢复 {name}
                  </Button>
                ))}
              </div>
            </Card>
          ) : null}

          <ProxyProvidersPanel backendId={activeBackendId} providers={data.providers} onUpdated={data.loadData} />
        </>
      )}

      <NodeEditorDrawer open={nodeDrawer.open} editing={nodeDrawer.item} groups={data.inventory.groups} onClose={() => setNodeDrawer({ open: false, item: null })} onUpdated={data.applyInventory} />
      <GroupEditorDrawer open={groupDrawer.open} editing={groupDrawer.item} availableMembers={data.availableMembers} onClose={() => setGroupDrawer({ open: false, item: null })} onUpdated={data.applyInventory} />
      {chainDrawer.mounted ? (
        <Suspense fallback={null}>
          <LazyChainEditorDrawer
            open={chainDrawer.open} editing={chainDrawer.item} groups={data.inventory.groups} nodes={data.inventory.proxies}
            onClose={() => setChainDrawer((prev) => ({ ...prev, open: false, item: null }))} onSaved={data.applyChainsResult}
          />
        </Suspense>
      ) : null}
    </div>
  );
}
