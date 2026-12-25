import { useCallback, useEffect, useMemo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { mihomoApi } from '@/api/mihomo';
import { useToast } from '@/context/ToastContext';
import type { GroupItemSummary, Inventory, ProxyItemSummary } from '@/types/glash';
import type { ProxyNode, ProxyProvider } from '@/types/mihomo';

const GROUP_TYPES = new Set(['Selector', 'URLTest', 'Fallback', 'LoadBalance', 'Smart']);
const HIDDEN_INTERNAL_GROUPS = new Set(['GLOBAL', '__glash_probe__']);

export function useProxiesData(backendId: string) {
  const { push } = useToast();
  const [proxies, setProxies] = useState<Record<string, ProxyNode>>({});
  const [providers, setProviders] = useState<ProxyProvider[]>([]);
  const [inventory, setInventory] = useState<Inventory>({
    proxies: [],
    groups: [],
    deletedProxies: [],
    deletedGroups: [],
  });
  const [loading, setLoading] = useState(true);
  const [delays, setDelays] = useState<Record<string, number>>({});
  const [testingNodes, setTestingNodes] = useState<Record<string, boolean>>({});
  const [testingGroups, setTestingGroups] = useState<Record<string, boolean>>({});

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const [proxyRes, providerRes, invRes] = await Promise.all([
        mihomoApi.getProxies(backendId),
        mihomoApi.getProxyProviders(backendId).catch(() => ({ providers: {} })),
        backendId === 'local' ? glashApi.getInventory().catch(() => null) : Promise.resolve(null),
      ]);
      setProxies(proxyRes.proxies ?? {});
      setProviders(
        Object.values(providerRes.providers ?? {}).filter((p) => p.vehicleType !== 'Compatible'),
      );
      if (invRes) setInventory(invRes);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '加载代理列表失败');
    } finally {
      setLoading(false);
    }
  }, [backendId, push]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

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
    return all.sort((a, b) => (order.get(a.name) ?? 9999) - (order.get(b.name) ?? 9999));
  }, [proxies, inventory.groups]);

  const availableMembers = useMemo(
    () => [
      'DIRECT',
      'REJECT',
      ...inventory.groups.map((g) => g.name),
      ...inventory.proxies.map((p) => p.name),
    ],
    [inventory.groups, inventory.proxies],
  );

  const selectNode = async (groupName: string, nodeName: string) => {
    try {
      await mihomoApi.selectProxy(backendId, groupName, nodeName);
      setProxies((prev) => ({ ...prev, [groupName]: { ...prev[groupName], now: nodeName } }));
      push('ok', `${groupName} → ${nodeName}`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '切换节点失败');
    }
  };

  const testNode = async (nodeName: string) => {
    setTestingNodes((prev) => ({ ...prev, [nodeName]: true }));
    try {
      const res = await mihomoApi.testProxyDelay(backendId, nodeName);
      setDelays((prev) => ({ ...prev, [nodeName]: res.delay }));
    } catch {
      setDelays((prev) => ({ ...prev, [nodeName]: 0 }));
    } finally {
      setTestingNodes((prev) => ({ ...prev, [nodeName]: false }));
    }
  };

  const testGroup = async (groupName: string) => {
    setTestingGroups((prev) => ({ ...prev, [groupName]: true }));
    try {
      const res = await mihomoApi.testGroupDelay(backendId, groupName);
      setDelays((prev) => ({ ...prev, ...res }));
      push('ok', `代理组「${groupName}」测速完成`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '测速失败');
    } finally {
      setTestingGroups((prev) => ({ ...prev, [groupName]: false }));
    }
  };

  const applyInventory = async (inv: Inventory) => {
    setInventory(inv);
    await loadData();
  };

  const restoreDeletedProxy = async (name: string) => {
    try {
      const inv = await glashApi.resetProxy(name);
      await applyInventory(inv);
      push('ok', `已恢复节点「${name}」`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '恢复失败');
    }
  };

  return {
    proxies,
    providers,
    inventory,
    groups,
    editableProxyMap,
    editableGroupMap,
    availableMembers,
    loading,
    delays,
    testingNodes,
    testingGroups,
    loadData,
    selectNode,
    testNode,
    testGroup,
    applyInventory,
    restoreDeletedProxy,
  };
}
