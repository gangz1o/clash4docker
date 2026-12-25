import { ArrowUpDown, FolderPlus, Plus, RefreshCw, Search } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { EmptyState } from '@/components/ui/EmptyState';
import { Input } from '@/components/ui/Field';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { AllNodesTable } from '@/features/proxies/AllNodesTable';
import { AutoSwitchPanel } from '@/features/proxies/AutoSwitchPanel';
import { GroupEditorDrawer } from '@/features/proxies/GroupEditorDrawer';
import { NodeEditorDrawer } from '@/features/proxies/NodeEditorDrawer';
import { ProxyGroupCard } from '@/features/proxies/ProxyGroupCard';
import { ProxyProvidersPanel } from '@/features/proxies/ProxyProvidersPanel';
import { useProxiesData } from '@/features/proxies/useProxiesData';
import type { GroupItemSummary, ProxyItemSummary } from '@/types/glash';

type ViewMode = 'groups' | 'nodes' | 'autoswitch';
const LOCAL_VIEW_OPTIONS: { value: ViewMode; label: string }[] = [
  { value: 'groups', label: '策略组视图' },
  { value: 'nodes', label: '全部节点' },
  { value: 'autoswitch', label: '智能选路' },
];
const REMOTE_VIEW_OPTIONS: { value: ViewMode; label: string }[] = [
  { value: 'groups', label: '策略组视图' },
  { value: 'nodes', label: '全部节点' },
];

export function ProxiesPage() {
  const { activeBackendId, overview } = useAppSession();
  const [view, setView] = useState<ViewMode>('groups');
  const [search, setSearch] = useState('');
  const [sortByDelay, setSortByDelay] = useState(false);
  const [nodeDrawer, setNodeDrawer] = useState<{ open: boolean; item: ProxyItemSummary | null }>({
    open: false,
    item: null,
  });
  const [groupDrawer, setGroupDrawer] = useState<{ open: boolean; item: GroupItemSummary | null }>({
    open: false,
    item: null,
  });

  const isLocal = activeBackendId === 'local';
  const canEdit = isLocal && !overview?.readOnly;
  const data = useProxiesData(activeBackendId);
  const selectorGroups = data.groups.filter((g) => g.type === 'Selector').map((g) => g.name);
  const viewOptions = isLocal ? LOCAL_VIEW_OPTIONS : REMOTE_VIEW_OPTIONS;
  const effectiveView: ViewMode = !isLocal && view === 'autoswitch' ? 'groups' : view;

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

      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <SegmentedControl options={viewOptions} value={effectiveView} onChange={setView} />
        {effectiveView !== 'autoswitch' ? (
          <div className="flex items-center gap-2 flex-wrap">
            <div className="relative w-52">
              <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
              <Input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="搜索节点或服务器..."
                className="pl-8 h-8 text-xs"
              />
            </div>
            {effectiveView === 'groups' ? (
              <Button
                size="sm"
                variant={sortByDelay ? 'primary' : 'secondary'}
                onClick={() => setSortByDelay((v) => !v)}
              >
                <ArrowUpDown className="w-3.5 h-3.5" />
                按延迟排序
              </Button>
            ) : null}
          </div>
        ) : null}
      </div>

      {effectiveView === 'autoswitch' ? (
        <AutoSwitchPanel
          selectorGroups={selectorGroups}
          readOnly={Boolean(overview?.readOnly)}
          onSwitched={data.loadData}
        />
      ) : effectiveView === 'nodes' ? (
        <AllNodesTable
          proxies={data.inventory.proxies}
          deletedProxies={data.inventory.deletedProxies}
          search={search}
          canEdit={canEdit}
          onEdit={(item) => setNodeDrawer({ open: true, item })}
          onRestoreDeleted={(name) => void data.restoreDeletedProxy(name)}
        />
      ) : (
        <>
          {!data.loading && data.groups.length === 0 ? (
            <EmptyState title="暂无可用代理组" description="请确认已加载包含 proxy-groups 的有效配置。" />
          ) : null}
          <div className="space-y-3">
            {data.groups.map((group) => {
              const gMeta = data.editableGroupMap[group.name];
              return (
                <ProxyGroupCard
                  key={group.name}
                  group={group}
                  allProxies={data.proxies}
                  editableProxyMap={canEdit ? data.editableProxyMap : {}}
                  customized={gMeta?.customized}
                  delays={data.delays}
                  testingNodes={data.testingNodes}
                  testingGroup={Boolean(data.testingGroups[group.name])}
                  search={search}
                  sortByDelay={sortByDelay}
                  onSelectNode={(g, n) => void data.selectNode(g, n)}
                  onTestNode={(n) => void data.testNode(n)}
                  onTestGroup={(g) => void data.testGroup(g)}
                  onEditGroup={canEdit && gMeta ? () => setGroupDrawer({ open: true, item: gMeta }) : undefined}
                  onEditNode={canEdit ? (item) => setNodeDrawer({ open: true, item }) : undefined}
                />
              );
            })}
          </div>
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
