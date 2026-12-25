import { ChevronRight, RefreshCw, Search, Sparkles, X } from 'lucide-react';
import { useMemo, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Input } from '@/components/ui/Field';
import { PillChip } from '@/components/ui/PillChip';
import { useToast } from '@/context/ToastContext';
import {
  policyTone,
  RuleProviderSearchResults,
} from '@/features/rules/RuleProviderSearchResults';
import { formatRelativeTime } from '@/lib/format';
import type { RuleProvider } from '@/types/mihomo';
import type { RuleProviderSearchResult } from '@/types/rulesets';

interface RuleProvidersCardProps {
  providers: RuleProvider[];
  policiesByProvider: Map<string, string[]>;
  isLocalBackend: boolean;
  busyProvider: string;
  updatingAll: boolean;
  updateProgress?: { done: number; total: number } | null;
  onInspect: (provider: RuleProvider, initialQuery?: string) => void;
  onUpdateProvider: (name: string) => Promise<void>;
  onUpdateAll: () => Promise<void>;
}

export function RuleProvidersCard({
  providers,
  policiesByProvider,
  isLocalBackend,
  busyProvider,
  updatingAll,
  updateProgress,
  onInspect,
  onUpdateProvider,
  onUpdateAll,
}: RuleProvidersCardProps) {
  const { push } = useToast();
  const [query, setQuery] = useState('');
  const [behaviorFilter, setBehaviorFilter] = useState('all');
  const [searchingContent, setSearchingContent] = useState(false);
  const [contentResult, setContentResult] = useState<RuleProviderSearchResult | null>(null);

  const behaviors = useMemo(() => {
    const set = new Set<string>();
    for (const p of providers) if (p.behavior) set.add(p.behavior);
    return Array.from(set);
  }, [providers]);

  const providerMap = useMemo(() => {
    const map = new Map<string, RuleProvider>();
    for (const p of providers) map.set(p.name, p);
    return map;
  }, [providers]);

  const filteredProviders = useMemo(() => {
    const q = query.trim().toLowerCase();
    return providers.filter((p) => {
      if (behaviorFilter !== 'all' && p.behavior !== behaviorFilter) return false;
      if (!q) return true;
      const policies = policiesByProvider.get(p.name) ?? [];
      return (
        p.name.toLowerCase().includes(q) ||
        p.behavior.toLowerCase().includes(q) ||
        policies.some((pol) => pol.toLowerCase().includes(q))
      );
    });
  }, [providers, behaviorFilter, query, policiesByProvider]);

  const runContentSearch = async (e?: FormEvent) => {
    e?.preventDefault();
    const q = query.trim();
    if (!q || !isLocalBackend) return;
    setSearchingContent(true);
    try {
      setContentResult(await glashApi.searchRuleProviders(q, 5));
    } catch (err) {
      push('err', err instanceof Error ? err.message : '跨规则集搜索失败');
    } finally {
      setSearchingContent(false);
    }
  };

  return (
    <Card className="space-y-3.5">
      <CardHeader
        title={`规则集（${providers.length}）`}
        description="点击任意规则集查看与检索内部明细；输入域名或 IP 回车可跨规则集反查"
        actions={
          <Button size="sm" disabled={updatingAll || Boolean(busyProvider)} onClick={() => void onUpdateAll()}>
            <RefreshCw className={`w-3.5 h-3.5 ${updatingAll ? 'animate-spin' : ''}`} />
            {updatingAll
              ? updateProgress
                ? `更新中 ${updateProgress.done}/${updateProgress.total}`
                : '全部刷新中...'
              : '全部更新'}
          </Button>
        }
      />

      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <form onSubmit={runContentSearch} className="flex items-center gap-2 flex-1 min-w-[240px] max-w-lg">
          <div className="relative flex-1">
            <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2" />
            <Input
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                if (!e.target.value.trim()) setContentResult(null);
              }}
              placeholder="筛选规则集名称，或输入域名/IP回车搜内容..."
              className="pl-8 pr-8 h-8 text-xs"
            />
            {query ? (
              <button
                type="button"
                onClick={() => {
                  setQuery('');
                  setContentResult(null);
                }}
                aria-label="清空搜索"
                className="absolute right-2.5 top-1/2 -translate-y-1/2 p-0.5 rounded-xs text-quiet hover:text-ink border-0 bg-transparent cursor-pointer"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            ) : null}
          </div>
          {isLocalBackend ? (
            <Button
              size="sm"
              variant="secondary"
              type="submit"
              disabled={!query.trim() || searchingContent}
              className="shrink-0"
            >
              <Sparkles className="w-3.5 h-3.5" />
              {searchingContent ? '检索中...' : '搜内容'}
            </Button>
          ) : null}
        </form>

        {behaviors.length > 1 ? (
          <div className="flex items-center gap-1 flex-wrap">
            {['all', ...behaviors].map((b) => (
              <PillChip
                key={b}
                tone="ink"
                active={behaviorFilter === b}
                onClick={() => setBehaviorFilter(b)}
              >
                {b === 'all' ? '全部' : b}
              </PillChip>
            ))}
          </div>
        ) : null}
      </div>

      {contentResult ? (
        <RuleProviderSearchResults
          result={contentResult}
          providerMap={providerMap}
          policiesByProvider={policiesByProvider}
          onInspect={onInspect}
          onDismiss={() => setContentResult(null)}
        />
      ) : null}

      {filteredProviders.length === 0 ? (
        <div className="py-6 text-center text-sm text-quiet">
          没有匹配「{query}」的规则集名称
          {isLocalBackend ? '，可点击上方「搜内容」在规则集内部检索域名或 IP' : ''}
        </div>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-2">
          {filteredProviders.map((p) => {
            const pols = policiesByProvider.get(p.name) ?? [];
            const isBusy = busyProvider === p.name;
            return (
              <div
                key={p.name}
                role="button"
                tabIndex={0}
                onClick={() => onInspect(p)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    onInspect(p);
                  }
                }}
                className="flex items-center justify-between gap-2 px-3 py-2.5 rounded-card border border-line bg-card hover:bg-shell hover:border-line-strong transition-colors cursor-pointer group"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex items-center gap-1.5 flex-wrap">
                    <span className="text-sm font-medium text-ink truncate">{p.name}</span>
                    {pols.map((pol) => (
                      <Badge key={pol} tone={policyTone(pol)}>
                        {pol}
                      </Badge>
                    ))}
                  </div>
                  <div className="flex items-center gap-1.5 flex-wrap text-xs text-quiet tabular">
                    <Badge variant="tag" size="xs" tone="info">{p.behavior}</Badge>
                    <Badge variant="tag" size="xs" tone="mute">{p.ruleCount.toLocaleString()} 条</Badge>
                    <span>{formatRelativeTime(p.updatedAt)}</span>
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={isBusy || updatingAll}
                    onClick={(e) => {
                      e.stopPropagation();
                      void onUpdateProvider(p.name);
                    }}
                    title="更新此规则集"
                  >
                    <RefreshCw className={`w-3.5 h-3.5 ${isBusy ? 'animate-spin' : ''}`} />
                    <span className="hidden sm:inline">更新</span>
                  </Button>
                  <ChevronRight className="w-4 h-4 text-quiet group-hover:text-ink transition-colors" />
                </div>
              </div>
            );
          })}
        </div>
      )}
    </Card>
  );
}
