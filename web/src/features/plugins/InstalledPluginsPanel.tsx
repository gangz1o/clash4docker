import { RefreshCw, Store } from 'lucide-react';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { Skeleton } from '@/components/ui/Skeleton';
import { InstalledPluginCard } from '@/features/plugins/InstalledPluginCard';
import type { InstalledPlugin } from '@/types/plugins';

interface InstalledPluginsPanelProps {
  items: InstalledPlugin[];
  loading: boolean;
  busyId: string | null;
  readOnly: boolean;
  onCheckUpdates: () => void;
  onOpenMarket: () => void;
  onToggle: (plugin: InstalledPlugin, enabled: boolean) => void;
  onMove: (pluginId: string, dir: -1 | 1) => void;
  onConfigure: (plugin: InstalledPlugin) => void;
  onOpenView: (plugin: InstalledPlugin) => void;
  onRunQuickAction: (plugin: InstalledPlugin) => void;
  onOpenLogs: (plugin: InstalledPlugin) => void;
  onUpgrade: (plugin: InstalledPlugin) => void;
  onUninstall: (plugin: InstalledPlugin) => void;
}

export function InstalledPluginsPanel({
  items,
  loading,
  busyId,
  readOnly,
  onCheckUpdates,
  onOpenMarket,
  onToggle,
  onMove,
  onConfigure,
  onOpenView,
  onRunQuickAction,
  onOpenLogs,
  onUpgrade,
  onUninstall,
}: InstalledPluginsPanelProps) {
  if (loading && items.length === 0) {
    return (
      <div className="space-y-3">
        {[1, 2].map((k) => (
          <Card key={k} className="p-4 space-y-3">
            <Skeleton className="h-5 w-48" />
            <Skeleton className="h-10 w-full" />
          </Card>
        ))}
      </div>
    );
  }

  if (items.length === 0) {
    return (
      <EmptyState
        title="暂无已安装插件"
        description="前往插件商店按需安装"
        action={
          <Button variant="primary" size="sm" onClick={onOpenMarket}>
            <Store className="w-4 h-4" />
            浏览商店
          </Button>
        }
      />
    );
  }

  const updateCount = items.filter((p) => p.hasUpdate).length;

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2 flex-nowrap text-xs text-quiet px-0.5">
        <span className="truncate min-w-0 tabular">
          {items.length} 个插件 · {items.filter((p) => p.enabled).length} 已启用
          {updateCount > 0 ? ` · ${updateCount} 可更新` : ''}
        </span>
        <Button size="xs" variant="secondary" className="shrink-0" onClick={onCheckUpdates} disabled={loading}>
          <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          检查更新
        </Button>
      </div>

      <div className="space-y-3">
        {items.map((plugin, idx) => (
          <InstalledPluginCard
            key={plugin.id}
            plugin={plugin}
            index={idx}
            total={items.length}
            busy={busyId === plugin.id}
            readOnly={readOnly}
            onToggle={onToggle}
            onMove={onMove}
            onConfigure={onConfigure}
            onOpenView={onOpenView}
            onRunQuickAction={onRunQuickAction}
            onOpenLogs={onOpenLogs}
            onUpgrade={onUpgrade}
            onUninstall={onUninstall}
          />
        ))}
      </div>
    </div>
  );
}
