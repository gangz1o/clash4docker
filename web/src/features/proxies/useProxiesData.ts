import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { mihomoApi } from '@/api/mihomo';
import { opsApi } from '@/api/ops';
import { useToast } from '@/context/ToastContext';
import {
  EMPTY_INVENTORY,
  GROUP_TYPES,
  HIDDEN_INTERNAL_GROUPS,
  type DelayTestOptions,
} from '@/features/proxies/proxyTestOpts';
import { useProxyDelayTests } from '@/features/proxies/useProxyDelayTests';
import type { ChainStatusItem } from '@/types/chains';
import type { GroupItemSummary, Inventory, ProxyItemSummary } from '@/types/glash';
import type { ProxyNode, ProxyProvider } from '@/types/mihomo';

export type { DelayTestOptions };

export function useProxiesData(backendId: string, mihomoMode?: string) {
  const { push } = useToast();
  const [proxies, setProxies] = useState<Record<string, ProxyNode>>({});
  const [providers, setProviders] = useState<ProxyProvider[]>([]);
  const [inventory, setInventory] = useState<Inventory>(EMPTY_INVENTORY);
  const [chains, setChains] = useState<ChainStatusItem[]>([]);
  const [loading, setLoading] = useState(true);

  const reqSeqRef = useRef(0);
  const proxiesRef = useRef(proxies);
  proxiesRef.current = proxies;

  const refreshProxiesSilent = useCallback(async () => {
    const seq = reqSeqRef.current;
    try {
      const proxyRes = await mihomoApi.getProxies(backendId);
      if (seq === reqSeqRef.current) setProxies(proxyRes.proxies ?? {});
    } catch {
      // keep existing proxy snapshot on transient refresh failure
    }
  }, [backendId]);

  const delayTests = useProxyDelayTests({
    backendId,
    reqSeqRef,
    proxiesRef,
    refreshProxiesSilent,
  });

  const { clearDelays, resetTestState, invalidateGroupDelays } = delayTests;

  const loadData = useCallback(async () => {
    const seq = ++reqSeqRef.current;
    setLoading(true);
    try {
      const [proxyRes, providerRes, invRes, chainsRes] = await Promise.all([
        mihomoApi.getProxies(backendId),
        mihomoApi.getProxyProviders(backendId).catch(() => ({ providers: {} })),
        backendId === 'local' ? glashApi.getInventory().catch(() => null) : Promise.resolve(null),
        backendId === 'local' ? opsApi.getChains().catch(() => ({ items: [] })) : Promise.resolve({ items: [] }),
      ]);
      if (seq !== reqSeqRef.current) return;
      setProxies(proxyRes.proxies ?? {});
      clearDelays();
      setProviders(
        Object.values(providerRes.providers ?? {}).filter((p) => p.vehicleType !== 'Compatible'),
      );
      setInventory(invRes ?? EMPTY_INVENTORY);
      setChains(chainsRes.items ?? []);
    } catch (err) {
      if (seq !== reqSeqRef.current) return;
      push('err', err instanceof Error ? err.message : '加载代理列表失败');
    } finally {
      if (seq === reqSeqRef.current) setLoading(false);
    }
  }, [backendId, clearDelays, push]);

  useEffect(() => {
    setProxies({});
    setProviders([]);
    setInventory(EMPTY_INVENTORY);
    setChains([]);
    resetTestState();
    void loadData();
  }, [backendId, loadData, resetTestState]);

  const editableProxyMap = useMemo(() => {
    const map: Record<string, ProxyItemSummary> = {};
    for (const p of inventory.proxies) map[p.name] = p;
    return map;
  }, [inventory.proxies]);

  const editableGroupMap = useMemo(() => {
    const map: Record<string, GroupItemSummary> = {};
    for (const g of inventory.groups) map[g.name] = g;
    return map;
  }, [inventory.groups]);

  const isGlobalMode = (mihomoMode ?? '').toLowerCase() === 'global';

  const groups = useMemo(() => {
    const all = Object.values(proxies).filter(
      (p) =>
        GROUP_TYPES.has(p.type) &&
        Array.isArray(p.all) &&
        p.all.length > 0 &&
        !HIDDEN_INTERNAL_GROUPS.has(p.name),
    );
    const order = new Map<string, number>();
    inventory.groups.forEach((g, idx) => order.set(g.name, idx));
    const rank = (name: string) => (name === 'GLOBAL' ? (isGlobalMode ? -1 : 99999) : order.get(name) ?? 9999);
    return all.sort((a, b) => rank(a.name) - rank(b.name));
  }, [proxies, inventory.groups, isGlobalMode]);

  const availableMembers = useMemo(
    () => [
      'DIRECT',
      'REJECT',
      ...inventory.groups.filter((g) => g.name !== 'GLOBAL').map((g) => g.name),
      ...inventory.proxies.filter((p) => p.chainRole !== 'internal').map((p) => p.name),
    ],
    [inventory.groups, inventory.proxies],
  );

  const selectNode = useCallback(
    async (groupName: string, nodeName: string) => {
      try {
        await mihomoApi.selectProxy(backendId, groupName, nodeName);
        setProxies((prev) => ({ ...prev, [groupName]: { ...prev[groupName], now: nodeName } }));
        invalidateGroupDelays(groupName);
        push('ok', `${groupName} → ${nodeName}`);
      } catch (err) {
        push('err', err instanceof Error ? err.message : '切换节点失败');
      }
    },
    [backendId, invalidateGroupDelays, push],
  );

  const applyInventory = useCallback(async (inv: Inventory) => {
    setInventory(inv);
    await loadData();
  }, [loadData]);

  const applyChainsResult = useCallback(async (items: ChainStatusItem[], inv: Inventory) => {
    setChains(items);
    setInventory(inv);
    await loadData();
  }, [loadData]);

  const restoreDeletedProxy = useCallback(async (name: string) => {
    try {
      await applyInventory(await glashApi.resetProxy(name));
      push('ok', `已恢复节点「${name}」`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '恢复失败');
    }
  }, [applyInventory, push]);

  const restoreDeletedGroup = useCallback(async (name: string) => {
    try {
      await applyInventory(await glashApi.resetGroup(name));
      push('ok', `已恢复策略组「${name}」`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '恢复策略组失败');
    }
  }, [applyInventory, push]);

  return {
    proxies, providers, inventory, chains, groups, isGlobalMode, editableProxyMap, editableGroupMap,
    availableMembers, loading,
    delays: delayTests.delays,
    testingNodes: delayTests.testingNodes,
    testingGroups: delayTests.testingGroups,
    testingAll: delayTests.testingAll,
    testOpts: delayTests.testOpts,
    setTestOpts: delayTests.setTestOpts,
    loadData, selectNode,
    testNode: delayTests.testNode,
    testGroup: delayTests.testGroup,
    testAllGroups: delayTests.testAllGroups,
    applyInventory, applyChainsResult, restoreDeletedProxy, restoreDeletedGroup,
  };
}
