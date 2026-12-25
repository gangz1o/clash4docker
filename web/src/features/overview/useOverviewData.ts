import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { mihomoApi } from '@/api/mihomo';
import { useToast } from '@/context/ToastContext';
import {
  countLeafNodes,
  GROUP_TYPES,
  pickDefaultGroup,
  PINNED_GROUP_KEY,
  readPinnedGroup,
} from '@/features/overview/overviewHelpers';
import type { ProxyNode, ProxyProvider } from '@/types/mihomo';
import type {
  ConnectivityReport,
  EgressReport,
  PurityReport,
} from '@/types/network';

export function useOverviewData(
  backendId: string,
  canStream: boolean,
  proxyRunning: boolean,
  mode?: string,
) {
  const { push } = useToast();
  const isLocal = backendId === 'local';

  const [proxies, setProxies] = useState<Record<string, ProxyNode>>({});
  const [proxyProviders, setProxyProviders] = useState<ProxyProvider[]>([]);
  const [rulesCount, setRulesCount] = useState(0);
  const [ruleProvidersCount, setRuleProvidersCount] = useState(0);
  const [delays, setDelays] = useState<Record<string, number>>({});
  const [testingNode, setTestingNode] = useState(false);

  const [egress, setEgress] = useState<EgressReport | null>(null);
  const [loadingEgress, setLoadingEgress] = useState(false);
  const [connectivity, setConnectivity] = useState<ConnectivityReport | null>(null);
  const [loadingConnect, setLoadingConnect] = useState(false);
  const [purity, setPurity] = useState<PurityReport | null>(null);
  const [loadingPurity, setLoadingPurity] = useState(false);

  const [pinnedGroup, setPinnedGroupState] = useState<string>(readPinnedGroup);
  const lastModeRef = useRef<string | undefined>(mode);

  const setPinnedGroup = useCallback((name: string) => {
    setPinnedGroupState(name);
    try {
      localStorage.setItem(PINNED_GROUP_KEY, name);
    } catch {
      // ignore storage errors
    }
  }, []);

  const loadMihomoMeta = useCallback(async () => {
    if (!canStream) {
      setProxies({});
      setProxyProviders([]);
      setRulesCount(0);
      setRuleProvidersCount(0);
      return;
    }
    const [pRes, ppRes, rRes, rpRes] = await Promise.all([
      mihomoApi.getProxies(backendId).catch(() => ({ proxies: {} })),
      mihomoApi.getProxyProviders(backendId).catch(() => ({ providers: {} })),
      mihomoApi.getRules(backendId).catch(() => ({ rules: [] })),
      mihomoApi.getRuleProviders(backendId).catch(() => ({ providers: {} })),
    ]);
    setProxies(pRes.proxies ?? {});
    setProxyProviders(
      Object.values(ppRes.providers ?? {}).filter((p) => p.vehicleType !== 'Compatible'),
    );
    setRulesCount(rRes.rules?.length ?? 0);
    setRuleProvidersCount(Object.keys(rpRes.providers ?? {}).length);
  }, [backendId, canStream]);

  const refreshEgress = useCallback(
    async (force = false) => {
      if (!isLocal) {
        setEgress(null);
        return;
      }
      setLoadingEgress(true);
      try {
        const res = await glashApi.networkEgress(force);
        setEgress(res);
        setPurity((prev) => {
          const nextIP = res.proxy.ipv4?.ip || res.proxy.ipv6?.ip || '';
          return prev && nextIP && prev.ip !== nextIP ? null : prev;
        });
      } catch {
        // leave prior result on transient failure
      } finally {
        setLoadingEgress(false);
      }
    },
    [isLocal],
  );

  const refreshConnectivity = useCallback(
    async (force = false) => {
      if (!isLocal) {
        setConnectivity(null);
        return;
      }
      setLoadingConnect(true);
      try {
        const res = await glashApi.networkConnectivity(force);
        setConnectivity(res);
      } catch {
        // ignore transient error
      } finally {
        setLoadingConnect(false);
      }
    },
    [isLocal],
  );

  const checkPurity = useCallback(
    async (force = false) => {
      if (!isLocal) return;
      setLoadingPurity(true);
      try {
        const targetIP = egress?.proxy.ipv4?.ip || egress?.proxy.ipv6?.ip || undefined;
        const res = await glashApi.networkPurity(targetIP, force);
        setPurity(res);
        if (res.error) push('warn', res.error);
      } catch (err) {
        push('err', err instanceof Error ? err.message : '纯净度检测失败');
      } finally {
        setLoadingPurity(false);
      }
    },
    [egress, isLocal, push],
  );

  useEffect(() => {
    void loadMihomoMeta();
  }, [loadMihomoMeta]);

  useEffect(() => {
    if (!isLocal) {
      setEgress(null);
      setConnectivity(null);
      setPurity(null);
      return;
    }
    void refreshEgress(false);
    void refreshConnectivity(false);
  }, [isLocal, proxyRunning, refreshEgress, refreshConnectivity]);

  useEffect(() => {
    if (!isLocal || !proxyRunning) return;
    if (lastModeRef.current && mode && lastModeRef.current !== mode) {
      const timer = window.setTimeout(() => {
        void refreshEgress(true);
        void refreshConnectivity(true);
      }, 400);
      lastModeRef.current = mode;
      return () => window.clearTimeout(timer);
    }
    lastModeRef.current = mode;
  }, [isLocal, mode, proxyRunning, refreshConnectivity, refreshEgress]);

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
        setProxies((prev) => ({
          ...prev,
          [groupName]: { ...prev[groupName], now: nodeName },
        }));
        push('ok', `${groupName} → ${nodeName}`);
        if (isLocal && proxyRunning) {
          window.setTimeout(() => {
            void refreshEgress(true);
            void refreshConnectivity(true);
          }, 450);
        }
      } catch (err) {
        push('err', err instanceof Error ? err.message : '切换节点失败');
      }
    },
    [backendId, isLocal, proxyRunning, push, refreshConnectivity, refreshEgress],
  );

  const testLeafDelay = useCallback(
    async (nodeName: string) => {
      setTestingNode(true);
      try {
        const res = await mihomoApi.testProxyDelay(backendId, nodeName);
        setDelays((prev) => ({ ...prev, [nodeName]: res.delay }));
      } catch {
        setDelays((prev) => ({ ...prev, [nodeName]: 0 }));
      } finally {
        setTestingNode(false);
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
    egress,
    loadingEgress,
    connectivity,
    loadingConnect,
    purity,
    loadingPurity,
    refreshEgress,
    refreshConnectivity,
    checkPurity,
    loadMihomoMeta,
    selectGroupNode,
    testLeafDelay,
  };
}
