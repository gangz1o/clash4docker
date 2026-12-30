import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { extractPermissionUpgradeError, pluginsApi } from '@/api/plugins';
import { useToast } from '@/context/ToastContext';
import { usePersistedSearch } from '@/hooks/usePersistedState';
import type {
  InstalledPlugin,
  MarketBrowseResult,
  MarketPluginItem,
  PluginReposState,
  PluginSortBy,
  RepoConfig,
} from '@/types/plugins';

export interface DynamicFormSources {
  proxyGroups: string[];
  proxies: string[];
  profiles: { id: string; name: string }[];
}

export interface PendingPermissionApproval {
  mode: 'install' | 'upgrade';
  pluginId: string;
  pluginName: string;
  repoId?: string;
  version: string;
  permissions: string[];
}

const TRUST_RANK: Record<string, number> = { official: 0, alliance: 1, custom: 2 };

export function usePluginsData() {
  const { push } = useToast();
  const [rawMarket, setRawMarket] = useState<MarketBrowseResult | null>(null);
  const [installed, setInstalled] = useState<InstalledPlugin[]>([]);
  const [reposState, setReposState] = useState<PluginReposState | null>(null);
  const [formSources, setFormSources] = useState<DynamicFormSources>({ proxyGroups: [], proxies: [], profiles: [] });
  const [loadingMarket, setLoadingMarket] = useState(true);
  const [loadingInstalled, setLoadingInstalled] = useState(true);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [query, setQuery] = usePersistedSearch('glash-search-plugins');
  const [label, setLabel] = useState('all');
  const [repoFilter, setRepoFilter] = useState('all');
  const [sortBy, setSortBy] = useState<PluginSortBy>('downloads');
  const [pendingApproval, setPendingApproval] = useState<PendingPermissionApproval | null>(null);
  const marketSeqRef = useRef(0);

  const loadMarket = useCallback(async (refresh = false) => {
    const seq = ++marketSeqRef.current;
    setLoadingMarket(true);
    try {
      const res = await pluginsApi.browseMarket({ sort: 'downloads', refresh });
      if (seq === marketSeqRef.current) setRawMarket(res);
    } catch (err) {
      if (seq === marketSeqRef.current) push('err', err instanceof Error ? err.message : '加载插件商店失败');
    } finally {
      if (seq === marketSeqRef.current) setLoadingMarket(false);
    }
  }, [push]);

  const loadInstalled = useCallback(async (checkUpdates = false) => {
    setLoadingInstalled(true);
    try {
      const res = await pluginsApi.listInstalled(checkUpdates);
      setInstalled(res.items ?? []);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '加载已安装插件失败');
    } finally {
      setLoadingInstalled(false);
    }
  }, [push]);

  const loadMeta = useCallback(async () => {
    const [reposRes, invRes, profRes] = await Promise.allSettled([
      pluginsApi.getRepos(),
      glashApi.getInventory(),
      glashApi.getProfiles(),
    ]);
    if (reposRes.status === 'fulfilled') setReposState(reposRes.value);
    setFormSources({
      proxyGroups: invRes.status === 'fulfilled' ? invRes.value.groups.map((g) => g.name) : [],
      proxies: invRes.status === 'fulfilled' ? invRes.value.proxies.map((p) => p.name) : [],
      profiles: profRes.status === 'fulfilled' ? profRes.value.items.map((p) => ({ id: p.id, name: p.name })) : [],
    });
  }, []);

  useEffect(() => {
    void loadMarket(false);
    void loadInstalled(false);
    void loadMeta();
  }, [loadMarket, loadInstalled, loadMeta]);

  // Zero-latency client-side filtering & sorting eliminates typing jank and overlapping HTTP storms.
  const market = useMemo<MarketBrowseResult | null>(() => {
    if (!rawMarket) return null;
    const q = query.trim().toLowerCase();
    const filtered = rawMarket.items.filter((it) => {
      if (repoFilter !== 'all' && it.repoId !== repoFilter) return false;
      if (label !== 'all' && !(it.manifest.labels ?? []).some((lb) => lb.toLowerCase() === label.toLowerCase())) {
        return false;
      }
      if (!q) return true;
      const hay = `${it.id} ${it.manifest.name} ${it.manifest.description} ${it.manifest.author} ${(it.manifest.labels ?? []).join(' ')}`.toLowerCase();
      return hay.includes(q);
    });
    const sorted = [...filtered].sort((a, b) => {
      if (sortBy === 'updated') return (b.updatedAt ?? '').localeCompare(a.updatedAt ?? '') || b.downloads - a.downloads;
      if (sortBy === 'name') return a.manifest.name.localeCompare(b.manifest.name, 'zh-CN');
      if (b.downloads !== a.downloads) return b.downloads - a.downloads;
      return (TRUST_RANK[a.repoTrust] ?? 2) - (TRUST_RANK[b.repoTrust] ?? 2) || a.manifest.name.localeCompare(b.manifest.name, 'zh-CN');
    });
    return { ...rawMarket, items: sorted, total: sorted.length };
  }, [rawMarket, query, label, repoFilter, sortBy]);

  const doInstall = useCallback(async (repoId: string, pluginId: string, pluginName: string, granted: string[]) => {
    setBusyId(pluginId);
    try {
      await pluginsApi.install(repoId, pluginId, granted);
      push('ok', `已安装插件「${pluginName}」，可在已安装列表中配置并启用`);
      await Promise.all([loadInstalled(false), loadMarket(false)]);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '安装插件失败');
    } finally {
      setBusyId(null);
    }
  }, [loadInstalled, loadMarket, push]);

  const requestInstall = useCallback((item: MarketPluginItem) => {
    const perms = item.manifest.permissions ?? [];
    if (perms.length > 0) {
      setPendingApproval({
        mode: 'install',
        pluginId: item.id,
        pluginName: item.manifest.name,
        repoId: item.repoId,
        version: item.manifest.version,
        permissions: perms,
      });
      return;
    }
    void doInstall(item.repoId, item.id, item.manifest.name, []);
  }, [doInstall]);

  const doUpgrade = useCallback(async (pluginId: string, pluginName: string, approved: string[] = []) => {
    setBusyId(pluginId);
    try {
      const res = await pluginsApi.upgrade(pluginId, approved);
      push('ok', `插件「${pluginName}」已升级至 v${res.plugin.manifest.version}`);
      await Promise.all([loadInstalled(false), loadMarket(false)]);
    } catch (err) {
      const permErr = extractPermissionUpgradeError(err);
      if (permErr) {
        setPendingApproval({
          mode: 'upgrade',
          pluginId,
          pluginName,
          version: permErr.newVersion,
          permissions: permErr.newPermissions,
        });
        return;
      }
      push('err', err instanceof Error ? err.message : '升级插件失败');
    } finally {
      setBusyId(null);
    }
  }, [loadInstalled, loadMarket, push]);

  const confirmPendingApproval = useCallback(async () => {
    const req = pendingApproval;
    if (!req) return;
    setPendingApproval(null);
    if (req.mode === 'install' && req.repoId) {
      await doInstall(req.repoId, req.pluginId, req.pluginName, req.permissions);
    } else {
      await doUpgrade(req.pluginId, req.pluginName, req.permissions);
    }
  }, [pendingApproval, doInstall, doUpgrade]);

  const toggleEnabled = useCallback(async (plugin: InstalledPlugin, enabled: boolean) => {
    setBusyId(plugin.id);
    try {
      await pluginsApi.updateConfig(plugin.id, { enabled, settings: plugin.settings ?? {}, cron: plugin.cron ?? '' });
      push('ok', enabled ? `已启用「${plugin.manifest.name}」` : `已停用「${plugin.manifest.name}」`);
      await Promise.all([loadInstalled(false), loadMarket(false)]);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '切换插件状态失败');
    } finally {
      setBusyId(null);
    }
  }, [loadInstalled, loadMarket, push]);

  const uninstall = useCallback(async (plugin: InstalledPlugin) => {
    setBusyId(plugin.id);
    try {
      await pluginsApi.uninstall(plugin.id);
      push('ok', `已卸载插件「${plugin.manifest.name}」`);
      await Promise.all([loadInstalled(false), loadMarket(false)]);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '卸载插件失败');
    } finally {
      setBusyId(null);
    }
  }, [loadInstalled, loadMarket, push]);

  const moveOrder = useCallback(async (pluginId: string, dir: -1 | 1) => {
    const idx = installed.findIndex((p) => p.id === pluginId);
    const target = idx + dir;
    if (idx < 0 || target < 0 || target >= installed.length) return;
    const next = [...installed];
    const [moved] = next.splice(idx, 1);
    next.splice(target, 0, moved);
    setInstalled(next);
    try {
      await pluginsApi.reorder(next.map((p) => p.id));
      push('ok', '已调整插件编译顺序');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '调整顺序失败');
      await loadInstalled(false);
    }
  }, [installed, loadInstalled, push]);

  const saveRepos = useCallback(async (repos: RepoConfig[]) => {
    const saved = await pluginsApi.saveRepos(repos);
    setReposState(saved);
    push('ok', '插件源配置已保存并刷新商店');
    await loadMarket(true);
  }, [loadMarket, push]);

  return {
    market, installed, reposState, formSources, loadingMarket, loadingInstalled, busyId,
    query, setQuery, label, setLabel, repoFilter, setRepoFilter, sortBy, setSortBy,
    pendingApproval, setPendingApproval, loadMarket, loadInstalled,
    requestInstall, doUpgrade, confirmPendingApproval, toggleEnabled, uninstall, moveOrder, saveRepos,
  };
}
