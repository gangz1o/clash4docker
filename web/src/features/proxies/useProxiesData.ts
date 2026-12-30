import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { ApiError } from '@/api/http';
import { mihomoApi } from '@/api/mihomo';
import { opsApi } from '@/api/ops';
import { useToast } from '@/context/ToastContext';
import { clearStaleGroupDelays, mergeGroupDelayResults } from '@/features/proxies/proxyDelay';
import {
  DEFAULT_TEST_OPTS,
  EMPTY_INVENTORY,
  GROUP_TYPES,
  HIDDEN_INTERNAL_GROUPS,
  loadTestOpts,
  saveTestOpts,
  type DelayTestOptions,
} from '@/features/proxies/proxyTestOpts';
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
  const [delays, setDelays] = useState<Record<string, number>>({});
  const [testingNodes, setTestingNodes] = useState<Record<string, boolean>>({});
  const [testingGroups, setTestingGroups] = useState<Record<string, boolean>>({});
  const [testingAll, setTestingAll] = useState(false);
  const [testOpts, setTestOptsState] = useState<DelayTestOptions>(loadTestOpts);

  const reqSeqRef = useRef(0);
  const proxiesRef = useRef(proxies);
  proxiesRef.current = proxies;
  const testOptsRef = useRef(testOpts);
  testOptsRef.current = testOpts;

  const setTestOpts = useCallback((next: DelayTestOptions) => {
    const clean: DelayTestOptions = {
      url: next.url.trim() || DEFAULT_TEST_OPTS.url,
      timeout: Math.max(1000, Math.min(30000, Number(next.timeout) || DEFAULT_TEST_OPTS.timeout)),
    };
    setTestOptsState(clean);
    saveTestOpts(clean);
  }, []);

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
  }, [backendId, push]);

  useEffect(() => {
    setProxies({});
    setProviders([]);
    setInventory(EMPTY_INVENTORY);
    setChains([]);
    setDelays({});
    setTestingNodes({});
    setTestingGroups({});
    setTestingAll(false);
    void loadData();
  }, [backendId, loadData]);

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
        setDelays((prev) => clearStaleGroupDelays(prev, groupName, proxiesRef.current));
        push('ok', `${groupName} → ${nodeName}`);
      } catch (err) {
        push('err', err instanceof Error ? err.message : '切换节点失败');
      }
    },
    [backendId, push],
  );

  const testNode = useCallback(
    async (nodeName: string) => {
      setTestingNodes((prev) => ({ ...prev, [nodeName]: true }));
      const opts = testOptsRef.current;
      try {
        const res = await mihomoApi.testProxyDelay(backendId, nodeName, opts.url, opts.timeout);
        setDelays((prev) => ({ ...prev, [nodeName]: res.delay }));
      } catch {
        setDelays((prev) => ({ ...prev, [nodeName]: 0 }));
      } finally {
        setTestingNodes((prev) => ({ ...prev, [nodeName]: false }));
      }
    },
    [backendId],
  );

  const testGroup = useCallback(
    async (groupName: string, silent = false) => {
      setTestingGroups((prev) => ({ ...prev, [groupName]: true }));
      const opts = testOptsRef.current;
      try {
        const res = await mihomoApi.testGroupDelay(backendId, groupName, opts.url, opts.timeout);
        setDelays((prev) => mergeGroupDelayResults(prev, groupName, res, proxiesRef.current));
        if (!silent) push('ok', `代理组「${groupName}」测速完成`);
      } catch (err) {
        if (err instanceof ApiError && err.status === 504) {
          setDelays((prev) => mergeGroupDelayResults(prev, groupName, {}, proxiesRef.current));
        }
        if (!silent) push('err', err instanceof Error ? err.message : '测速失败');
      } finally {
        setTestingGroups((prev) => ({ ...prev, [groupName]: false }));
      }
    },
    [backendId, push],
  );

  const testAllGroups = useCallback(
    async (groupNames: string[]) => {
      if (groupNames.length === 0 || testingAll) return;
      setTestingAll(true);
      try {
        let idx = 0;
        const worker = async () => {
          while (idx < groupNames.length) await testGroup(groupNames[idx++], true);
        };
        await Promise.all(Array.from({ length: Math.min(3, groupNames.length) }, worker));
        push('ok', `已完成全部 ${groupNames.length} 个策略组测速`);
      } finally {
        setTestingAll(false);
      }
    },
    [testGroup, testingAll, push],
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
    availableMembers, loading, delays, testingNodes, testingGroups, testingAll, testOpts,
    setTestOpts, loadData, selectNode, testNode, testGroup, testAllGroups, applyInventory,
    applyChainsResult, restoreDeletedProxy, restoreDeletedGroup,
  };
}
