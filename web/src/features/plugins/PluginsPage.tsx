import { RefreshCw, Store } from 'lucide-react';
import { useState } from 'react';
import { pluginsApi } from '@/api/plugins';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { InstalledPluginsPanel } from '@/features/plugins/InstalledPluginsPanel';
import { PluginConfigDrawer } from '@/features/plugins/PluginConfigDrawer';
import { PluginDetailDrawer } from '@/features/plugins/PluginDetailDrawer';
import { PluginLogsDrawer } from '@/features/plugins/PluginLogsDrawer';
import { PluginMarketPanel } from '@/features/plugins/PluginMarketPanel';
import { PluginPermissionDialog } from '@/features/plugins/PluginPermissionDialog';
import { PluginReposDrawer } from '@/features/plugins/PluginReposDrawer';
import { PluginViewDrawer } from '@/features/plugins/PluginViewDrawer';
import { usePluginsData } from '@/features/plugins/usePluginsData';
import type { InstalledPlugin, MarketPluginItem } from '@/types/plugins';

type PluginsTab = 'market' | 'installed';

export function PluginsPage() {
  const { overview } = useAppSession();
  const { push } = useToast();
  const readOnly = Boolean(overview?.readOnly);

  const data = usePluginsData();
  const [tab, setTab] = useState<PluginsTab>('market');
  const [detailItem, setDetailItem] = useState<MarketPluginItem | null>(null);
  const [configPlugin, setConfigPlugin] = useState<InstalledPlugin | null>(null);
  const [viewPlugin, setViewPlugin] = useState<InstalledPlugin | null>(null);
  const [logsPlugin, setLogsPlugin] = useState<InstalledPlugin | null>(null);
  const [reposOpen, setReposOpen] = useState(false);
  const [confirmUninstall, setConfirmUninstall] = useState<InstalledPlugin | null>(null);
  const [runningQuickId, setRunningQuickId] = useState<string | null>(null);

  const updateCount = data.installed.filter((p) => p.hasUpdate).length;

  const handleQuickAction = async (plugin: InstalledPlugin) => {
    const caps = plugin.manifest.capabilities;
    let actionId = '';
    if (caps.includes('action') && (plugin.manifest.actions?.length ?? 0) > 0) {
      actionId = plugin.manifest.actions![0].id;
    } else if (caps.includes('cron')) {
      actionId = '__run_cron__';
    } else if (caps.includes('notify')) {
      actionId = '__test_notify__';
    } else {
      return;
    }
    setRunningQuickId(plugin.id);
    try {
      const res = await pluginsApi.executeAction(plugin.id, actionId);
      push('ok', res.message || `插件「${plugin.manifest.name}」执行完成`);
      await data.loadInstalled(false);
      if (res.refreshView && caps.includes('view')) {
        setViewPlugin(plugin);
      }
    } catch (err) {
      push('err', err instanceof Error ? err.message : '执行插件操作失败');
    } finally {
      setRunningQuickId(null);
    }
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title="插件商店"
        subtitle="支持社区开发者按规范发布插件，一键安装、可视化配置、安全沙箱运行与多仓库联盟订阅"
        actions={
          <>
            <Button size="sm" variant="secondary" onClick={() => setReposOpen(true)}>
              <Store className="w-3.5 h-3.5" />
              仓库管理
            </Button>
            <Button
              size="sm"
              variant="secondary"
              disabled={data.loadingMarket || data.loadingInstalled}
              onClick={() => {
                void data.loadMarket(true);
                void data.loadInstalled(true);
              }}
            >
              <RefreshCw
                className={`w-3.5 h-3.5 ${data.loadingMarket || data.loadingInstalled ? 'animate-spin' : ''}`}
              />
              刷新索引
            </Button>
          </>
        }
      />

      <SegmentedControl
        value={tab}
        onChange={setTab}
        options={[
          {
            value: 'market',
            label: `插件商店${data.market ? ` (${data.market.total})` : ''}`,
          },
          {
            value: 'installed',
            label: `已安装 (${data.installed.length})${updateCount > 0 ? ` · ${updateCount} 更新` : ''}`,
          },
        ]}
      />

      {tab === 'market' ? (
        <PluginMarketPanel
          market={data.market}
          loading={data.loadingMarket}
          busyId={data.busyId}
          readOnly={readOnly}
          query={data.query}
          onQueryChange={data.setQuery}
          label={data.label}
          onLabelChange={data.setLabel}
          repoFilter={data.repoFilter}
          onRepoFilterChange={data.setRepoFilter}
          sortBy={data.sortBy}
          onSortChange={data.setSortBy}
          onRefresh={() => void data.loadMarket(true)}
          onOpenRepos={() => setReposOpen(true)}
          onSelect={setDetailItem}
          onInstall={data.requestInstall}
          onUpgrade={(item) => void data.doUpgrade(item.id, item.manifest.name)}
        />
      ) : (
        <InstalledPluginsPanel
          items={data.installed}
          loading={data.loadingInstalled}
          busyId={data.busyId ?? runningQuickId}
          readOnly={readOnly}
          onCheckUpdates={() => void data.loadInstalled(true)}
          onOpenMarket={() => setTab('market')}
          onToggle={(p, enabled) => void data.toggleEnabled(p, enabled)}
          onMove={(id, dir) => void data.moveOrder(id, dir)}
          onConfigure={setConfigPlugin}
          onOpenView={setViewPlugin}
          onRunQuickAction={(p) => void handleQuickAction(p)}
          onOpenLogs={setLogsPlugin}
          onUpgrade={(p) => void data.doUpgrade(p.id, p.manifest.name)}
          onUninstall={setConfirmUninstall}
        />
      )}

      <PluginDetailDrawer
        item={detailItem}
        busy={detailItem ? data.busyId === detailItem.id : false}
        readOnly={readOnly}
        onClose={() => setDetailItem(null)}
        onInstall={(item) => {
          setDetailItem(null);
          data.requestInstall(item);
        }}
        onUpgrade={(item) => {
          setDetailItem(null);
          void data.doUpgrade(item.id, item.manifest.name);
        }}
      />

      <PluginConfigDrawer
        plugin={configPlugin}
        readOnly={readOnly}
        sources={data.formSources}
        onClose={() => setConfigPlugin(null)}
        onSaved={async () => {
          await Promise.all([data.loadInstalled(false), data.loadMarket(false)]);
        }}
      />

      <PluginViewDrawer
        plugin={viewPlugin}
        readOnly={readOnly}
        onClose={() => setViewPlugin(null)}
      />

      <PluginLogsDrawer
        plugin={logsPlugin}
        readOnly={readOnly}
        onClose={() => setLogsPlugin(null)}
      />

      <PluginReposDrawer
        open={reposOpen}
        readOnly={readOnly}
        state={data.reposState}
        onClose={() => setReposOpen(false)}
        onSave={data.saveRepos}
      />

      <PluginPermissionDialog
        pending={data.pendingApproval}
        onCancel={() => data.setPendingApproval(null)}
        onConfirm={() => void data.confirmPendingApproval()}
      />

      <ConfirmDialog
        open={confirmUninstall !== null}
        title="卸载此插件？"
        description={
          confirmUninstall
            ? `确定卸载「${confirmUninstall.manifest.name}」吗？该插件的本地代码、持久化数据与运行日志将被一并清除。`
            : ''
        }
        confirmText="确认卸载"
        cancelText="取消"
        tone="danger"
        onCancel={() => setConfirmUninstall(null)}
        onConfirm={() => {
          const target = confirmUninstall;
          setConfirmUninstall(null);
          if (target) void data.uninstall(target);
        }}
      />
    </div>
  );
}
