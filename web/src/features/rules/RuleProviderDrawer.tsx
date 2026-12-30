import { Check, Copy, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { SearchInput } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { Tooltip } from '@/components/ui/Tooltip';
import { useToast } from '@/context/ToastContext';
import { policyTone } from '@/features/rules/RuleProviderSearchResults';
import { useCopyFeedback } from '@/hooks/useCopyFeedback';
import { formatRelativeTime } from '@/lib/format';
import type { RuleProvider } from '@/types/mihomo';
import type { RuleProviderEntryItem, RuleProviderInspectResult } from '@/types/rulesets';

const PAGE_SIZE = 100;
const MAX_LOADED_ITEMS = 500;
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
  provider, policies, initialQuery = '', isLocalBackend, updating, onClose, onRefreshProvider,
}: RuleProviderDrawerProps) {
  const { push } = useToast();
  const [query, setQuery] = useState(initialQuery);
  const [debouncedQuery, setDebouncedQuery] = useState(initialQuery);
  const [meta, setMeta] = useState<RuleProviderInspectResult | null>(null);
  const [items, setItems] = useState<RuleProviderEntryItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [error, setError] = useState('');
  const { copiedKey, copy, reset: resetCopy } = useCopyFeedback(1200);
  const fetchCtrlRef = useRef<AbortController | null>(null);

  useEffect(() => {
    fetchCtrlRef.current?.abort();
    fetchCtrlRef.current = null;
    if (!provider) {
      setQuery('');
      setDebouncedQuery('');
      setMeta(null);
      setItems([]);
      setError('');
      setLoading(false);
      setLoadingMore(false);
      resetCopy();
      return;
    }
    setQuery(initialQuery);
    setDebouncedQuery(initialQuery);
    setMeta(null);
    setItems([]);
    setError('');
  }, [provider?.name, initialQuery, resetCopy]);

  useEffect(() => {
    if (!provider) return;
    const timer = window.setTimeout(() => setDebouncedQuery(query), 180);
    return () => window.clearTimeout(timer);
  }, [provider, query]);

  const fetchEntries = useCallback(async (offset: number, append: boolean, q: string) => {
    if (!provider || !isLocalBackend) return;
    fetchCtrlRef.current?.abort();
    const ctrl = new AbortController();
    fetchCtrlRef.current = ctrl;
    if (append) setLoadingMore(true);
    else setLoading(true);
    setError('');
    try {
      const limit = append ? Math.min(PAGE_SIZE, Math.max(0, MAX_LOADED_ITEMS - offset)) : PAGE_SIZE;
      if (limit <= 0) return;
      const res = await glashApi.inspectRuleProvider(provider.name, q, offset, limit, ctrl.signal);
      if (ctrl.signal.aborted) return;
      setMeta(res);
      setItems((prev) => {
        const next = append ? [...prev, ...(res.items ?? [])] : (res.items ?? []);
        return next.length > MAX_LOADED_ITEMS ? next.slice(0, MAX_LOADED_ITEMS) : next;
      });
    } catch (err) {
      if (!ctrl.signal.aborted) setError(err instanceof Error ? err.message : '加载规则集内容失败');
    } finally {
      if (!ctrl.signal.aborted) {
        setLoading(false);
        setLoadingMore(false);
      }
    }
  }, [provider, isLocalBackend]);

  useEffect(() => {
    if (provider && isLocalBackend) void fetchEntries(0, false, debouncedQuery);
    return () => { fetchCtrlRef.current?.abort(); };
  }, [provider, isLocalBackend, debouncedQuery, fetchEntries]);

  const handleRefresh = async () => {
    if (!provider) return;
    await onRefreshProvider(provider.name);
    if (isLocalBackend) await fetchEntries(0, false, debouncedQuery);
  };

  const handleCopy = async (text: string, key: string) => {
    if (await copy(text, key)) push('ok', `已复制：${text}`);
    else push('err', '复制失败');
  };

  const remaining = meta ? Math.max(0, meta.matched - items.length) : 0;
  const reachedCap = items.length >= MAX_LOADED_ITEMS && remaining > 0;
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
            <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
              <Badge variant="tag" size="xs" tone="info" className="shrink-0">{provider.behavior}</Badge>
              {fmt ? <Badge variant="tag" size="xs" tone="mute" className="shrink-0">{fmt}</Badge> : null}
              <Badge variant="tag" size="xs" tone="mute" className="shrink-0">{provider.vehicleType}</Badge>
              {meta?.source ? <Badge size="xs" tone="ok" className="shrink-0">{SOURCE_LABELS[meta.source] ?? meta.source}</Badge> : null}
            </div>
            {policies.length > 0 ? (
              <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar text-xs">
                <span className="text-quiet shrink-0 whitespace-nowrap">绑定策略：</span>
                {policies.map((pol) => (
                  <Badge key={pol} size="xs" tone={policyTone(pol)} className="shrink-0">{pol}</Badge>
                ))}
              </div>
            ) : null}
            {meta?.url ? (
              <div className="flex items-center gap-2 text-xs text-ink-2">
                <span className="text-quiet shrink-0">来源：</span>
                <Tooltip content={meta.url}>
                  <span className="mono truncate flex-1 min-w-0">{meta.url}</span>
                </Tooltip>
                <Button
                  size="icon-xs"
                  variant="ghost"
                  onClick={() => void handleCopy(meta.url ?? '', 'url')}
                  aria-label="复制来源地址"
                  tooltip="复制来源地址"
                >
                  {copiedKey === 'url' ? <Check className="w-3.5 h-3.5 text-st-ok-tx" /> : <Copy className="w-3.5 h-3.5" />}
                </Button>
              </div>
            ) : null}
          </div>

          {!isLocalBackend ? (
            <div className="p-3.5 rounded-card bg-st-warn-bg text-st-warn-tx text-xs">
              远端实例不支持读取规则集明细，请切换至本机实例。
            </div>
          ) : (
            <>
              <div className="space-y-2">
                <SearchInput value={query} onValueChange={setQuery} placeholder="搜索域名、IP 或关键词..." aria-label="搜索规则集内容" />
                {meta ? (
                  <div className="flex items-center justify-between text-xs text-quiet tabular">
                    <span>
                      {debouncedQuery.trim()
                        ? `匹配 ${meta.matched.toLocaleString()} / ${meta.total.toLocaleString()} 条`
                        : `共 ${meta.total.toLocaleString()} 条（已加载 ${items.length.toLocaleString()}）`}
                    </span>
                    <span>点击复制</span>
                  </div>
                ) : null}
              </div>

              {loading ? (
                <div className="p-6 text-center rounded-card bg-well text-sm text-quiet">加载中...</div>
              ) : error ? (
                <div className="p-3.5 rounded-card bg-st-err-bg text-st-err-tx text-sm break-words">{error}</div>
              ) : items.length === 0 ? (
                <div className="p-6 text-center rounded-card bg-well text-sm text-quiet">
                  {debouncedQuery.trim() ? `未匹配「${debouncedQuery.trim()}」` : '暂无条目'}
                </div>
              ) : (
                <div className="space-y-2.5">
                  <div className="rounded-card bg-well p-1.5 space-y-0.5">
                    {items.map((item) => {
                      const key = `row-${item.line}`;
                      return (
                        <button
                          key={key}
                          type="button"
                          onClick={() => void handleCopy(item.value, key)}
                          className="w-full text-left px-2.5 py-1.5 rounded-md flex items-center gap-3 hover:bg-well-hover/70 transition-colors border-0 bg-transparent cursor-pointer group"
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
                  {reachedCap ? (
                    <div className="text-center text-xs text-quiet py-1">
                      已达预览上限 {MAX_LOADED_ITEMS} 条（剩余 {remaining.toLocaleString()} 条请通过上方搜索定位）
                    </div>
                  ) : remaining > 0 ? (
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
