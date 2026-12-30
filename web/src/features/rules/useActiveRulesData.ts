import { useCallback, useEffect, useRef, useState, type MutableRefObject } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { useToast } from '@/context/ToastContext';
import { usePersistedSearch } from '@/hooks/usePersistedState';
import type { RuleEntry, RuleProvider } from '@/types/mihomo';

export interface ActiveRulesCache {
  backendId: string;
  rules: RuleEntry[];
  providers: RuleProvider[];
  visibleLimit: number;
}

export function useActiveRulesData(
  activeBackendId: string,
  initialLimit: number,
  cacheRef?: MutableRefObject<ActiveRulesCache | null>,
) {
  const { push } = useToast();
  const cached = cacheRef?.current?.backendId === activeBackendId ? cacheRef.current : null;

  const [rules, setRules] = useState<RuleEntry[]>(() => cached?.rules ?? []);
  const [providers, setProviders] = useState<RuleProvider[]>(() => cached?.providers ?? []);
  const [query, setQuery] = usePersistedSearch('glash-search-active-rules');
  const [visibleLimit, setVisibleLimit] = useState(() => cached?.visibleLimit ?? initialLimit);
  const [loading, setLoading] = useState(!cached);
  const [busyProvider, setBusyProvider] = useState('');
  const [updatingAll, setUpdatingAll] = useState(false);
  const [updateProgress, setUpdateProgress] = useState<{ done: number; total: number } | null>(null);

  const loadCtrlRef = useRef<AbortController | null>(null);
  const updateAllCtrlRef = useRef<AbortController | null>(null);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      loadCtrlRef.current?.abort();
      updateAllCtrlRef.current?.abort();
    };
  }, []);

  useEffect(() => {
    if (!cacheRef) return;
    if (rules.length > 0 || providers.length > 0 || !loading) {
      cacheRef.current = { backendId: activeBackendId, rules, providers, visibleLimit };
    }
  }, [cacheRef, activeBackendId, rules, providers, visibleLimit, loading]);

  const load = useCallback(async () => {
    loadCtrlRef.current?.abort();
    const ctrl = new AbortController();
    loadCtrlRef.current = ctrl;
    setLoading(true);
    try {
      const [rulesRes, provRes] = await Promise.all([
        mihomoApi.getRules(activeBackendId, ctrl.signal),
        mihomoApi.getRuleProviders(activeBackendId, ctrl.signal).catch(() => ({ providers: {} })),
      ]);
      if (ctrl.signal.aborted || !mountedRef.current) return;
      setRules(rulesRes.rules ?? []);
      setProviders(
        Object.values(provRes.providers ?? {}).sort((a, b) => a.name.localeCompare(b.name)),
      );
    } catch (err) {
      if (!ctrl.signal.aborted && mountedRef.current) {
        push('err', err instanceof Error ? err.message : '加载规则失败');
      }
    } finally {
      if (loadCtrlRef.current === ctrl) {
        loadCtrlRef.current = null;
        if (mountedRef.current) setLoading(false);
      }
    }
  }, [activeBackendId, push]);

  useEffect(() => {
    if (cacheRef?.current?.backendId === activeBackendId) {
      setRules(cacheRef.current.rules);
      setProviders(cacheRef.current.providers);
      setVisibleLimit(cacheRef.current.visibleLimit);
      setLoading(false);
      return;
    }
    void load();
  }, [activeBackendId, cacheRef, load]);

  const updateProvider = useCallback(
    async (name: string) => {
      setBusyProvider(name);
      try {
        await mihomoApi.updateRuleProvider(activeBackendId, name);
        if (!mountedRef.current) return;
        await load();
        push('ok', `规则集「${name}」已刷新`);
      } catch (err) {
        if (mountedRef.current) push('err', err instanceof Error ? err.message : '刷新失败');
      } finally {
        if (mountedRef.current) setBusyProvider('');
      }
    },
    [activeBackendId, load, push],
  );

  const updateAllProviders = useCallback(async () => {
    if (providers.length === 0 || updatingAll) return;
    updateAllCtrlRef.current?.abort();
    const ctrl = new AbortController();
    updateAllCtrlRef.current = ctrl;
    setUpdatingAll(true);
    const total = providers.length;
    setUpdateProgress({ done: 0, total });
    let okCount = 0;
    let failCount = 0;
    let cursor = 0;
    try {
      const worker = async () => {
        while (cursor < total && !ctrl.signal.aborted) {
          const item = providers[cursor++];
          try {
            await mihomoApi.updateRuleProvider(activeBackendId, item.name, ctrl.signal);
            okCount += 1;
          } catch {
            if (!ctrl.signal.aborted) failCount += 1;
          } finally {
            if (!ctrl.signal.aborted && mountedRef.current) {
              setUpdateProgress({ done: okCount + failCount, total });
            }
          }
        }
      };
      await Promise.all(Array.from({ length: Math.min(4, total) }, worker));
      if (ctrl.signal.aborted || !mountedRef.current) return;
      await load();
      push(
        failCount === 0 ? 'ok' : 'warn',
        failCount === 0
          ? `全部 ${okCount} 个规则集已刷新`
          : `已刷新 ${okCount} 个规则集，${failCount} 个刷新失败`,
      );
    } finally {
      if (updateAllCtrlRef.current === ctrl) {
        updateAllCtrlRef.current = null;
        if (mountedRef.current) {
          setUpdatingAll(false);
          setUpdateProgress(null);
        }
      }
    }
  }, [activeBackendId, load, providers, push, updatingAll]);

  return {
    rules,
    providers,
    query,
    setQuery,
    visibleLimit,
    setVisibleLimit,
    loading,
    busyProvider,
    updatingAll,
    updateProgress,
    load,
    updateProvider,
    updateAllProviders,
  };
}
