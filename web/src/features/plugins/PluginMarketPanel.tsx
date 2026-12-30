import { AlertTriangle, RefreshCw, Store } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { SearchInput, Select } from '@/components/ui/Field';
import { PillChip } from '@/components/ui/PillChip';
import { Skeleton } from '@/components/ui/Skeleton';
import { PluginMarketCard } from '@/features/plugins/PluginMarketCard';
import type { MarketBrowseResult, MarketPluginItem, PluginSortBy } from '@/types/plugins';

interface PluginMarketPanelProps {
  market: MarketBrowseResult | null;
  loading: boolean;
  busyId: string | null;
  readOnly: boolean;
  query: string;
  onQueryChange: (v: string) => void;
  label: string;
  onLabelChange: (v: string) => void;
  repoFilter: string;
  onRepoFilterChange: (v: string) => void;
  sortBy: PluginSortBy;
  onSortChange: (v: PluginSortBy) => void;
  onRefresh: () => void;
  onOpenRepos: () => void;
  onSelect: (item: MarketPluginItem) => void;
  onInstall: (item: MarketPluginItem) => void;
  onUpgrade: (item: MarketPluginItem) => void;
}

const SORT_OPTIONS = [
  { value: 'downloads', label: '热门下载' },
  { value: 'updated', label: '最近更新' },
  { value: 'name', label: '按名称排序' },
];

const PAGE_SIZE = 36;

export function PluginMarketPanel({
  market,
  loading,
  busyId,
  readOnly,
  query,
  onQueryChange,
  label,
  onLabelChange,
  repoFilter,
  onRepoFilterChange,
  sortBy,
  onSortChange,
  onRefresh,
  onOpenRepos,
  onSelect,
  onInstall,
  onUpgrade,
}: PluginMarketPanelProps) {
  const [visibleCount, setVisibleCount] = useState(PAGE_SIZE);

  useEffect(() => {
    setVisibleCount(PAGE_SIZE);
  }, [query, label, repoFilter, sortBy]);

  const repoOptions = useMemo(
    () => [
      { value: 'all', label: '全部仓库源' },
      ...(market?.repos ?? [])
        .filter((r) => r.enabled)
        .map((r) => ({ value: r.id, label: r.name })),
    ],
    [market?.repos],
  );

  const repoErrors = Object.entries(market?.repoErrors ?? {});
  const visibleItems = useMemo(
    () => (market?.items ?? []).slice(0, visibleCount),
    [market?.items, visibleCount],
  );

  return (
    <div className="space-y-4">
      <Card className="p-3.5 space-y-3">
        <div className="flex flex-col sm:flex-row sm:items-center gap-2">
          <SearchInput
            compact
            value={query}
            onValueChange={onQueryChange}
            placeholder="搜索插件、作者或标签..."
            wrapperClassName="w-full sm:w-auto sm:flex-1 sm:min-w-[200px]"
          />
          <div className="flex items-center gap-2 flex-nowrap w-full sm:w-auto">
            <Select
              variant="compact"
              value={repoFilter}
              onChange={(e) => onRepoFilterChange(e.target.value)}
              options={repoOptions}
              aria-label="筛选插件源"
              className="flex-1 min-w-0 sm:flex-none sm:w-[155px]"
            />
            <Select
              variant="compact"
              value={sortBy}
              onChange={(e) => onSortChange(e.target.value as PluginSortBy)}
              options={SORT_OPTIONS}
              aria-label="排序方式"
              className="flex-1 min-w-0 sm:flex-none sm:w-[125px]"
            />
          </div>
        </div>

        {(market?.labels?.length ?? 0) > 0 ? (
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar max-w-full">
            <PillChip active={label === 'all'} className="shrink-0" onClick={() => onLabelChange('all')}>
              全部 ({market?.total ?? 0})
            </PillChip>
            {(market?.labels ?? []).map((lb) => (
              <PillChip key={lb} active={label === lb} className="shrink-0" onClick={() => onLabelChange(lb)}>
                {lb}
              </PillChip>
            ))}
          </div>
        ) : null}
      </Card>

      {repoErrors.length > 0 ? (
        <div className="rounded-card bg-st-warn-bg px-3.5 py-2.5 flex flex-wrap sm:flex-nowrap items-start justify-between gap-2.5">
          <div className="flex items-start gap-2 text-xs text-st-warn-tx min-w-0">
            <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />
            <div className="space-y-0.5 min-w-0">
              <div className="font-medium">部分仓库拉取失败</div>
              {repoErrors.map(([rid, msg]) => (
                <div key={rid} className="opacity-85 break-all">
                  {rid}: {msg}
                </div>
              ))}
            </div>
          </div>
          <Button size="xs" variant="secondary" onClick={onOpenRepos} className="shrink-0">
            <Store className="w-3.5 h-3.5" />
            仓库管理
          </Button>
        </div>
      ) : null}

      {loading && !market ? (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4 gap-3.5">
          {[1, 2, 3, 4, 5, 6].map((k) => (
            <Card key={k} className="p-4 space-y-3">
              <div className="flex items-center gap-3">
                <Skeleton className="w-11 h-11 rounded-card" />
                <div className="flex-1 space-y-1.5">
                  <Skeleton className="h-4 w-32" />
                  <Skeleton className="h-3 w-20" />
                </div>
              </div>
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-6 w-full" />
            </Card>
          ))}
        </div>
      ) : (market?.items?.length ?? 0) === 0 ? (
        <EmptyState
          title="无匹配插件"
          description="尝试调整筛选或刷新索引"
          action={
            <div className="flex items-center justify-center gap-2 flex-nowrap">
              <Button size="sm" variant="secondary" className="shrink-0" onClick={onRefresh}>
                <RefreshCw className="w-3.5 h-3.5" />
                刷新索引
              </Button>
              <Button size="sm" variant="primary" className="shrink-0" onClick={onOpenRepos}>
                <Store className="w-3.5 h-3.5" />
                仓库管理
              </Button>
            </div>
          }
        />
      ) : (
        <div className="space-y-4">
          <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4 gap-3.5">
            {visibleItems.map((item) => (
              <PluginMarketCard
                key={`${item.repoId}:${item.id}`}
                item={item}
                busy={busyId === item.id}
                readOnly={readOnly}
                statsEnabled={market!.statsEnabled}
                onSelect={onSelect}
                onInstall={onInstall}
                onUpgrade={onUpgrade}
              />
            ))}
          </div>
          {(market?.items?.length ?? 0) > visibleCount ? (
            <div className="flex justify-center">
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setVisibleCount((c) => c + PAGE_SIZE)}
              >
                加载更多（剩余 {(market?.items?.length ?? 0) - visibleCount}）
              </Button>
            </div>
          ) : null}
        </div>
      )}
    </div>
  );
}
