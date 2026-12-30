import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { useToast } from '@/context/ToastContext';
import {
  countLeafNodes,
  GROUP_TYPES,
  pickDefaultGroup,
  PINNED_GROUP_KEY,
  readPinnedGroup,
} from '@/features/overview/overviewHelpers';
import { useOverviewProbes } from '@/features/overview/useOverviewProbes';
import type { ProxyNode, ProxyProvider } from '@/types/mihomo';

export function useOverviewData(
  backendId: string,
  canStream: boolean,
  proxyRunning: boolean,
  mode?: string,
) {
  const { push } = useToast();
  const isLocal = backendId === 'local';
  const probes = useOverviewProbes(backendId, proxyRunning, mode);

  const [proxies, setProxies] = useState<Record<string, ProxyNode>>({});
  const [proxyProviders, setProxyProviders] = useState<ProxyProvider[]>([]);
  const [rulesCount, setRulesCount] = useState(0);
  const [ruleProvidersCount, setRuleProvidersCount] = useState(0);
  const [delays, setDelays] = useState<Record<string, number>>({});
  const [testingNode, setTestingNode] = useState(false);
  const [pinnedGroup, setPinnedGroupState] = useState<string>(readPinnedGroup);

  const switchTimerRef = useRef<number | null>(null);
  const mountedRef = useRef(true);
  const metaCtrlRef = useRef<AbortController | null>(null);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      metaCtrlRef.current?.abort();
      metaCtrlRef.current = null;
      if (switchTimerRef.current !== null) window.clearTimeout(switchTimerRef.current);
    };
  }, []);

  const setPinnedGroup = useCallback((name: string) => {
    setPinnedGroupState(name);
    try {
      localStorage.setItem(PINNED_GROUP_KEY, name);
    } catch {
      // ignore storage errors
    }
  }, []);

  const loadMihomoMeta = useCallback(async () => {
    metaCtrlRef.current?.abort();
    metaCtrlRef.current = null;
    if (!canStream) {
      setProxies({});
      setProxyProviders([]);
      setRulesCount(0);
      setRuleProvidersCount(0);
      return;
    }
    const ctrl = new AbortController();
    metaCtrlRef.current = ctrl;
    const [pRes, ppRes, rRes, rpRes] = await Promise.all([
      mihomoApi.getProxies(backendId, ctrl.signal).catch(() => ({ proxies: {} })),
      mihomoApi.getProxyProviders(backendId, ctrl.signal).catch(() => ({ providers: {} })),
      mihomoApi.getRules(backendId, ctrl.signal).catch(() => ({ rules: [] })),
      mihomoApi.getRuleProviders(backendId, ctrl.signal).catch(() => ({ providers: {} })),
    ]);
    if (!mountedRef.current || ctrl.signal.aborted) return;
    setProxies(pRes.proxies ?? {});
    setProxyProviders(
      Object.values(ppRes.providers ?? {}).filter((p) => p.vehicleType !== 'Compatible'),
    );
    setRulesCount(rRes.rules?.length ?? 0);
    setRuleProvidersCount(Object.keys(rpRes.providers ?? {}).length);
  }, [backendId, canStream]);

  useEffect(() => {
    setDelays({});
    void loadMihomoMeta();
    return () => {
      metaCtrlRef.current?.abort();
      metaCtrlRef.current = null;
    };
  }, [loadMihomoMeta]);

  const groups = useMemo(
    () =>
      Object.values(proxies).filter(
        (p) => GROUP_TYPES.has(p.type) && Array.isArray(p.all) && p.all.length > 0,
      ),
    [proxies],
  );
  const leafNodeCount = useMemo(() => countLeafNodes(proxies), [proxies]);
  const activeGroupName = useMemo(() => {
    if (pinnedGroup && groups.some((g) => g.name === pinnedGroup)) return pinnedGroup;
    return pickDefaultGroup(groups, mode);
  }, [groups, mode, pinnedGroup]);

  const selectGroupNode = useCallback(
    async (groupName: string, nodeName: string) => {
      try {
        await mihomoApi.selectProxy(backendId, groupName, nodeName);
        if (!mountedRef.current) return;
        setProxies((prev) => ({ ...prev, [groupName]: { ...prev[groupName], now: nodeName } }));
        push('ok', `${groupName} → ${nodeName}`);
        if (isLocal && proxyRunning) {
          if (switchTimerRef.current !== null) window.clearTimeout(switchTimerRef.current);
          switchTimerRef.current = window.setTimeout(() => {
            switchTimerRef.current = null;
            void probes.refreshEgress(true);
            void probes.refreshConnectivity(true);
          }, 450);
        }
      } catch (err) {
        if (mountedRef.current) {
          push('err', err instanceof Error ? err.message : '切换节点失败');
        }
      }
    },
    [backendId, isLocal, probes.refreshConnectivity, probes.refreshEgress, proxyRunning, push],
  );

  const testLeafDelay = useCallback(
    async (nodeName: string) => {
      setTestingNode(true);
      try {
        const res = await mihomoApi.testProxyDelay(backendId, nodeName);
        if (mountedRef.current) setDelays((prev) => ({ ...prev, [nodeName]: res.delay }));
      } catch {
        if (mountedRef.current) setDelays((prev) => ({ ...prev, [nodeName]: 0 }));
      } finally {
        if (mountedRef.current) setTestingNode(false);
      }
    },
    [backendId],
  );

  return {
    proxies,
    proxyProviders,
    groups,
    leafNodeCount,
    rulesCount,
    ruleProvidersCount,
    activeGroupName,
    setPinnedGroup,
    delays,
    testingNode,
    ...probes,
    loadMihomoMeta,
    selectGroupNode,
    testLeafDelay,
  };
}
