import { Check, Copy, RefreshCw, Search, X } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { useToast } from '@/context/ToastContext';
import { policyTone } from '@/features/rules/RuleProviderSearchResults';
import { formatRelativeTime } from '@/lib/format';
import { copyToClipboard } from '@/lib/theme';
import type { RuleProvider } from '@/types/mihomo';
import type { RuleProviderEntryItem, RuleProviderInspectResult } from '@/types/rulesets';

const PAGE_SIZE = 100;
const SOURCE_LABELS: Record<string, string> = {
  cache: '本地缓存',
  file: '本地文件',
  inline: '内联规则',
  remote: '远端直读',
};

interface RuleProviderDrawerProps {
  provider: RuleProvider | null;
  policies: string[];
  initialQuery?: string;
  isLocalBackend: boolean;
  updating: boolean;
  onClose: () => void;
  onRefreshProvider: (name: string) => Promise<void>;
}

export function RuleProviderDrawer({
  provider,
  policies,
  initialQuery = '',
  isLocalBackend,
  updating,
  onClose,
  onRefreshProvider,
}: RuleProviderDrawerProps) {
  const { push } = useToast();
  const [query, setQuery] = useState(initialQuery);
  const [debouncedQuery, setDebouncedQuery] = useState(initialQuery);
  const [meta, setMeta] = useState<RuleProviderInspectResult | null>(null);
  const [items, setItems] = useState<RuleProviderEntryItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [error, setError] = useState('');
  const [copiedKey, setCopiedKey] = useState('');

  useEffect(() => {
    if (!provider) return;
    setQuery(initialQuery);
    setDebouncedQuery(initialQuery);
    setMeta(null);
    setItems([]);
    setError('');
  }, [provider?.name, initialQuery]);

  useEffect(() => {
    const timer = window.setTimeout(() => setDebouncedQuery(query), 180);
    return () => window.clearTimeout(timer);
  }, [query]);

  const fetchEntries = useCallback(async (offset: number, append: boolean, q: string) => {
    if (!provider || !isLocalBackend) return;
    if (append) setLoadingMore(true);
    else setLoading(true);
    setError('');
    try {
      const res = await glashApi.inspectRuleProvider(provider.name, q, offset, PAGE_SIZE);
      setMeta(res);
      setItems((prev) => (append ? [...prev, ...(res.items ?? [])] : res.items ?? []));
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载规则集内容失败');
    } finally {
      setLoading(false);
      setLoadingMore(false);
    }
  }, [provider, isLocalBackend]);

  useEffect(() => {
    if (provider && isLocalBackend) void fetchEntries(0, false, debouncedQuery);
  }, [provider, isLocalBackend, debouncedQuery, fetchEntries]);

  const handleRefresh = async () => {
    if (!provider) return;
    await onRefreshProvider(provider.name);
    if (isLocalBackend) await fetchEntries(0, false, debouncedQuery);
  };

  const handleCopy = async (text: string, key: string) => {
    const ok = await copyToClipboard(text);
    if (ok) {
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey((prev) => (prev === key ? '' : prev)), 1200);
      push('ok', `已复制：${text}`);
    } else {
      push('err', '复制失败');
    }
  };

  const remaining = meta ? Math.max(0, meta.matched - items.length) : 0;
  const fmt = (meta?.format || provider?.format || '').toUpperCase();

  return (
    <InspectorDrawer
      open={Boolean(provider)}
      title={provider ? `规则集：${provider.name}` : '规则集详情'}
      subtitle={
        provider
          ? `${provider.behavior} · ${provider.ruleCount.toLocaleString()} 条 · 更新于 ${formatRelativeTime(provider.updatedAt)}`
          : undefined
      }
      onClose={onClose}
      footer={
        <>
          {provider ? (
            <Button size="sm" variant="secondary" disabled={updating} onClick={() => void handleRefresh()}>
              <RefreshCw className={`w-3.5 h-3.5 ${updating ? 'animate-spin' : ''}`} />
              刷新规则集
            </Button>
          ) : null}
          <Button size="sm" variant="ghost" onClick={onClose}>关闭</Button>
        </>
      }
    >
      {provider ? (
        <div className="space-y-4">
          <div className="p-3.5 rounded-card bg-well space-y-2.5">
            <div className="flex flex-wrap items-center gap-1.5">
              <Badge variant="tag" size="xs" tone="info">{provider.behavior}</Badge>
              {fmt ? <Badge variant="tag" size="xs" tone="mute">{fmt}</Badge> : null}
              <Badge variant="tag" size="xs" tone="mute">{provider.vehicleType}</Badge>
              {meta?.source ? <Badge tone="ok">{SOURCE_LABELS[meta.source] ?? meta.source}</Badge> : null}
            </div>
            {policies.length > 0 ? (
              <div className="flex flex-wrap items-center gap-1.5 text-xs">
                <span className="text-quiet">绑定策略：</span>
                {policies.map((pol) => (
                  <Badge key={pol} tone={policyTone(pol)}>
                    {pol}
                  </Badge>
                ))}
              </div>
            ) : null}
            {meta?.url ? (
              <div className="flex items-center gap-2 text-xs text-ink-2">
                <span className="text-quiet shrink-0">来源：</span>
                <span className="mono truncate flex-1" title={meta.url}>
                  {meta.url}
                </span>
                <button
                  type="button"
                  onClick={() => void handleCopy(meta.url ?? '', 'url')}
                  className="shrink-0 p-1 rounded-xs text-quiet hover:text-ink hover:bg-card border-0 bg-transparent cursor-pointer"
                  aria-label="复制来源地址"
                >
                  {copiedKey === 'url' ? <Check className="w-3.5 h-3.5 text-st-ok-tx" /> : <Copy className="w-3.5 h-3.5" />}
                </button>
              </div>
            ) : null}
          </div>

          {!isLocalBackend ? (
            <div className="p-3.5 rounded-card bg-st-warn-bg text-st-warn-tx border border-st-warn-bd text-sm">
              当前连接的是远端 Mihomo 实例。Mihomo Controller API 不直接返回规则集明细，切换到「本机 Mihomo」可查看并检索规则集内部全部条目。
            </div>
          ) : (
            <>
              <div className="space-y-2">
                <div className="relative">
                  <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2" />
                  <Input
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="搜索此规则集内的域名、IP 或关键词..."
                    className="pl-8 pr-8 h-9 text-sm"
                  />
                  {query ? (
                    <button
                      type="button"
                      onClick={() => setQuery('')}
                      aria-label="清空搜索"
                      className="absolute right-2.5 top-1/2 -translate-y-1/2 p-0.5 rounded-xs text-quiet hover:text-ink border-0 bg-transparent cursor-pointer"
                    >
                      <X className="w-3.5 h-3.5" />
                    </button>
                  ) : null}
                </div>
                {meta ? (
                  <div className="flex items-center justify-between text-xs text-quiet tabular">
                    <span>
                      {debouncedQuery.trim()
                        ? `匹配 ${meta.matched.toLocaleString()} / 共 ${meta.total.toLocaleString()} 条`
                        : `共 ${meta.total.toLocaleString()} 条（已加载 ${items.length.toLocaleString()} 条）`}
                    </span>
                    <span>点击条目可复制</span>
                  </div>
                ) : null}
              </div>

              {loading ? (
                <div className="p-6 text-center rounded-card bg-well text-sm text-quiet">
                  正在解析规则集内容...
                </div>
              ) : error ? (
                <div className="p-3.5 rounded-card bg-st-err-bg text-st-err-tx border border-st-err-bd text-sm break-words">
                  {error}
                </div>
              ) : items.length === 0 ? (
                <div className="p-6 text-center rounded-card bg-well text-sm text-quiet">
                  {debouncedQuery.trim() ? `未找到包含「${debouncedQuery.trim()}」的规则` : '该规则集当前没有条目'}
                </div>
              ) : (
                <div className="space-y-2.5">
                  <div className="rounded-card border border-line divide-y divide-line overflow-hidden bg-card">
                    {items.map((item) => {
                      const key = `row-${item.line}`;
                      return (
                        <button
                          key={key}
                          type="button"
                          onClick={() => void handleCopy(item.value, key)}
                          className="w-full text-left px-3 py-2 flex items-center gap-3 hover:bg-shell transition-colors border-0 bg-transparent cursor-pointer group"
                        >
                          <span className="w-11 shrink-0 text-right mono text-2xs text-quiet tabular">{item.line}</span>
                          <span className="mono text-xs text-ink break-all flex-1">{item.value}</span>
                          <span className="shrink-0 opacity-0 group-hover:opacity-100 transition-opacity text-quiet">
                            {copiedKey === key ? <Check className="w-3.5 h-3.5 text-st-ok-tx" /> : <Copy className="w-3.5 h-3.5" />}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                  {remaining > 0 ? (
                    <Button
                      size="sm"
                      variant="secondary"
                      className="w-full"
                      disabled={loadingMore}
                      onClick={() => void fetchEntries(items.length, true, debouncedQuery)}
                    >
                      {loadingMore ? '正在加载更多...' : `加载更多（剩余 ${remaining.toLocaleString()} 条）`}
                    </Button>
                  ) : null}
                </div>
              )}
            </>
          )}
        </div>
      ) : null}
    </InspectorDrawer>
  );
}
