import { FolderPlus, Plus, RefreshCw, RotateCcw } from 'lucide-react';
import { useCallback, useDeferredValue, useEffect, useMemo, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { PageHeader } from '@/components/ui/PageHeader';
import { useAppSession } from '@/context/AppSessionContext';
import { AllNodesTable } from '@/features/proxies/AllNodesTable';
import { AutoSwitchPanel } from '@/features/proxies/AutoSwitchPanel';
import { GroupEditorDrawer } from '@/features/proxies/GroupEditorDrawer';
import { NodeEditorDrawer } from '@/features/proxies/NodeEditorDrawer';
import { ProxiesToolbar, type ProxiesViewMode } from '@/features/proxies/ProxiesToolbar';
import { ProxyGroupCard } from '@/features/proxies/ProxyGroupCard';
import { ProxyProvidersPanel } from '@/features/proxies/ProxyProvidersPanel';
import { loadExpandedMap, saveExpandedMap } from '@/features/proxies/proxyTestOpts';
import { useProxiesData } from '@/features/proxies/useProxiesData';
import type { GroupItemSummary, ProxyItemSummary } from '@/types/glash';

const LOCAL_VIEW_OPTIONS: { value: ProxiesViewMode; label: string }[] = [
  { value: 'groups', label: '策略组视图' },
  { value: 'nodes', label: '全部节点' },
  { value: 'autoswitch', label: '智能选路' },
];
const REMOTE_VIEW_OPTIONS: { value: ProxiesViewMode; label: string }[] = [
  { value: 'groups', label: '策略组视图' },
  { value: 'nodes', label: '全部节点' },
];

export function ProxiesPage() {
  const { activeBackendId, overview, mihomoConfig } = useAppSession();
  const [view, setView] = useState<ProxiesViewMode>('groups');
  const [search, setSearch] = useState('');
  const deferredSearch = useDeferredValue(search);
  const [sortByDelay, setSortByDelay] = useState(false);
  const [hideTimeout, setHideTimeout] = useState(false);
  const [expandedMap, setExpandedMap] = useState<Record<string, boolean>>(loadExpandedMap);
  const [nodeDrawer, setNodeDrawer] = useState<{ open: boolean; item: ProxyItemSummary | null }>({ open: false, item: null });
  const [groupDrawer, setGroupDrawer] = useState<{ open: boolean; item: GroupItemSummary | null }>({ open: false, item: null });

  const isLocal = activeBackendId === 'local';
  const canEdit = isLocal && !overview?.readOnly;
  const data = useProxiesData(activeBackendId, mihomoConfig?.mode);

  const selectorGroups = useMemo(() => data.groups.filter((g) => g.type === 'Selector').map((g) => g.name), [data.groups]);
  const groupMembersMap = useMemo(() => {
    const map: Record<string, string[]> = {};
    for (const g of data.groups) map[g.name] = g.all ?? [];
    return map;
  }, [data.groups]);

  const viewOptions = isLocal ? LOCAL_VIEW_OPTIONS : REMOTE_VIEW_OPTIONS;
  const effectiveView: ProxiesViewMode = !isLocal && view === 'autoswitch' ? 'groups' : view;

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

  useEffect(() => {
    if (data.isGlobalMode) {
      setExpandedMap((prev) => (prev.GLOBAL === true ? prev : { ...prev, GLOBAL: true }));
    }
  }, [data.isGlobalMode]);

  const handleEditNode = useCallback((item: ProxyItemSummary) => setNodeDrawer({ open: true, item }), []);
  const emptyEditMap = useMemo<Record<string, ProxyItemSummary>>(() => ({}), []);

  return (
    <div className="space-y-4">
      <PageHeader
        title="代理与节点"
        subtitle={`${data.groups.length} 个策略组 · ${data.inventory.proxies.length} 个已配置节点 · 点击任意图标可浏览更换，支持在线编辑并热重载`}
        actions={
          <>
            {canEdit ? (
              <>
                <Button size="sm" variant="primary" onClick={() => setNodeDrawer({ open: true, item: null })}>
                  <Plus className="w-3.5 h-3.5" />
                  新增节点
                </Button>
                <Button size="sm" variant="secondary" onClick={() => setGroupDrawer({ open: true, item: null })}>
                  <FolderPlus className="w-3.5 h-3.5" />
                  新增策略组
                </Button>
              </>
            ) : null}
            <Button size="sm" variant="secondary" onClick={() => void data.loadData()} disabled={data.loading}>
              <RefreshCw className={`w-3.5 h-3.5 ${data.loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
          </>
        }
      />

      <ProxiesToolbar
        viewOptions={viewOptions}
        effectiveView={effectiveView}
        onChangeView={setView}
        search={search}
        onChangeSearch={setSearch}
        sortByDelay={sortByDelay}
        onToggleSort={() => setSortByDelay((v) => !v)}
        hideTimeout={hideTimeout}
        onToggleHideTimeout={() => setHideTimeout((v) => !v)}
        allExpanded={allExpanded}
        onToggleExpandAll={handleToggleExpandAll}
        testingAll={data.testingAll}
        onTestAllGroups={() => void data.testAllGroups(data.groups.map((g) => g.name))}
        testOpts={data.testOpts}
        onChangeTestOpts={data.setTestOpts}
      />

      {effectiveView === 'autoswitch' ? (
        <AutoSwitchPanel
          backendId={activeBackendId}
          selectorGroups={selectorGroups}
          groupMembersMap={groupMembersMap}
          readOnly={Boolean(overview?.readOnly)}
          onSwitched={data.loadData}
        />
      ) : effectiveView === 'nodes' ? (
        <AllNodesTable
          proxies={data.inventory.proxies}
          allProxies={data.proxies}
          delays={data.delays}
          testingNodes={data.testingNodes}
          deletedProxies={data.inventory.deletedProxies}
          search={deferredSearch}
          canEdit={canEdit}
          onTestNode={(name) => void data.testNode(name)}
          onEdit={handleEditNode}
          onRestoreDeleted={(name) => void data.restoreDeletedProxy(name)}
        />
      ) : (
        <>
          {!data.loading && data.groups.length === 0 ? (
            <EmptyState title="暂无可用代理组" description="请确认已加载包含 proxy-groups 的有效配置。" />
          ) : null}
          <div className="space-y-3">
            {data.groups.map((group, idx) => {
              const gMeta = data.editableGroupMap[group.name];
              return (
                <ProxyGroupCard
                  key={group.name}
                  group={group}
                  allProxies={data.proxies}
                  editableProxyMap={canEdit ? data.editableProxyMap : emptyEditMap}
                  customized={gMeta?.customized}
                  isGlobalActive={group.name === 'GLOBAL' && data.isGlobalMode}
                  expanded={isGroupExpanded(group.name, idx)}
                  onToggleExpand={handleToggleExpand}
                  delays={data.delays}
                  testingNodes={data.testingNodes}
                  testingGroup={Boolean(data.testingGroups[group.name])}
                  search={deferredSearch}
                  sortByDelay={sortByDelay}
                  hideTimeout={hideTimeout}
                  onSelectNode={data.selectNode}
                  onTestNode={data.testNode}
                  onTestGroup={data.testGroup}
                  onEditGroup={canEdit && gMeta ? () => setGroupDrawer({ open: true, item: gMeta }) : undefined}
                  onEditNode={canEdit ? handleEditNode : undefined}
                />
              );
            })}
          </div>

          {canEdit && data.inventory.deletedGroups.length > 0 ? (
            <Card className="p-4">
              <div className="text-xs font-medium text-ink-2 mb-2">已隐藏 / 删除的订阅策略组（可随时恢复）</div>
              <div className="flex flex-wrap gap-2">
                {data.inventory.deletedGroups.map((name) => (
                  <Button key={name} size="sm" variant="secondary" onClick={() => void data.restoreDeletedGroup(name)}>
                    <RotateCcw className="w-3.5 h-3.5" />
                    恢复 {name}
                  </Button>
                ))}
              </div>
            </Card>
          ) : null}

          <ProxyProvidersPanel backendId={activeBackendId} providers={data.providers} onUpdated={data.loadData} />
        </>
      )}

      <NodeEditorDrawer
        open={nodeDrawer.open}
        editing={nodeDrawer.item}
        groups={data.inventory.groups}
        onClose={() => setNodeDrawer({ open: false, item: null })}
        onUpdated={data.applyInventory}
      />
      <GroupEditorDrawer
        open={groupDrawer.open}
        editing={groupDrawer.item}
        availableMembers={data.availableMembers}
        onClose={() => setGroupDrawer({ open: false, item: null })}
        onUpdated={data.applyInventory}
      />
    </div>
  );
}
