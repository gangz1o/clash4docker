import { ApiError, apiRequest, apiUrl } from '@/api/http';
import type {
  AllianceRepoEntry,
  InstalledPlugin,
  MarketBrowseResult,
  MarketDetailResult,
  PermissionUpgradePayload,
  PluginActionResult,
  PluginDryRunPreview,
  PluginLogEntry,
  PluginReposState,
  PluginSortBy,
  RepoConfig,
  ViewSpec,
} from '@/types/plugins';

const u = (path: string) => apiUrl(path);

export function pluginIconUrl(opts: {
  id?: string;
  repoUrl?: string;
  branch?: string;
  iconPath?: string;
}): string | null {
  if (!opts.iconPath && !opts.id) return null;
  const params = new URLSearchParams();
  if (opts.id) params.set('id', opts.id);
  if (opts.repoUrl) params.set('repoUrl', opts.repoUrl);
  if (opts.branch) params.set('branch', opts.branch);
  if (opts.iconPath) params.set('path', opts.iconPath);
  return u(`api/glash/plugins/icon?${params.toString()}`);
}

export function extractPermissionUpgradeError(err: unknown): PermissionUpgradePayload | null {
  if (!(err instanceof ApiError) || err.status !== 409) return null;
  const p = err.payload as Partial<PermissionUpgradePayload> | undefined;
  if (p && p.code === 'PERMISSION_UPGRADE_REQUIRED' && Array.isArray(p.newPermissions)) {
    return p as PermissionUpgradePayload;
  }
  return null;
}

export const pluginsApi = {
  browseMarket: (params: {
    q?: string;
    label?: string;
    repo?: string;
    sort?: PluginSortBy;
    refresh?: boolean;
  }) => {
    const sp = new URLSearchParams();
    if (params.q) sp.set('q', params.q);
    if (params.label && params.label !== 'all') sp.set('label', params.label);
    if (params.repo && params.repo !== 'all') sp.set('repo', params.repo);
    if (params.sort) sp.set('sort', params.sort);
    if (params.refresh) sp.set('refresh', 'true');
    return apiRequest<MarketBrowseResult>(u(`api/glash/plugins/market?${sp.toString()}`));
  },

  marketDetail: (repoId: string, pluginId: string) => {
    const sp = new URLSearchParams({ repo: repoId, id: pluginId });
    return apiRequest<MarketDetailResult>(u(`api/glash/plugins/market/detail?${sp.toString()}`));
  },

  allianceRepos: (refresh = false) =>
    apiRequest<{ repos: AllianceRepoEntry[]; error?: string }>(
      u(`api/glash/plugins/alliance?refresh=${refresh}`),
    ),

  getRepos: () => apiRequest<PluginReposState>(u('api/glash/plugins/repos')),

  saveRepos: (repos: RepoConfig[]) =>
    apiRequest<PluginReposState>(u('api/glash/plugins/repos'), {
      method: 'PUT',
      body: JSON.stringify({ repos }),
    }),

  listInstalled: (checkUpdates = false) =>
    apiRequest<{ items: InstalledPlugin[] }>(
      u(`api/glash/plugins/installed?checkUpdates=${checkUpdates}`),
    ),

  installedDetail: (pluginId: string) =>
    apiRequest<{ readme: string; source: string }>(
      u(`api/glash/plugins/installed/${encodeURIComponent(pluginId)}`),
    ),

  install: (repoId: string, pluginId: string, grantedPermissions: string[]) =>
    apiRequest<{ plugin: InstalledPlugin }>(u('api/glash/plugins/install'), {
      method: 'POST',
      body: JSON.stringify({ repoId, pluginId, grantedPermissions }),
    }),

  upgrade: (pluginId: string, approvedNewPermissions: string[] = []) =>
    apiRequest<{ plugin: InstalledPlugin }>(
      u(`api/glash/plugins/installed/${encodeURIComponent(pluginId)}/upgrade`),
      {
        method: 'POST',
        body: JSON.stringify({ approvedNewPermissions }),
      },
    ),

  uninstall: (pluginId: string) =>
    apiRequest<{ ok: boolean }>(
      u(`api/glash/plugins/installed/${encodeURIComponent(pluginId)}`),
      { method: 'DELETE' },
    ),

  updateConfig: (
    pluginId: string,
    payload: {
      enabled: boolean;
      settings: Record<string, unknown>;
      cron: string;
      grantedPermissions?: string[];
    },
  ) =>
    apiRequest<{ plugin: InstalledPlugin }>(
      u(`api/glash/plugins/installed/${encodeURIComponent(pluginId)}/config`),
      {
        method: 'PUT',
        body: JSON.stringify(payload),
      },
    ),

  dryRunConfig: (
    pluginId: string,
    payload: {
      enabled: boolean;
      settings: Record<string, unknown>;
      cron: string;
      grantedPermissions?: string[];
    },
  ) =>
    apiRequest<PluginDryRunPreview>(
      u(`api/glash/plugins/installed/${encodeURIComponent(pluginId)}/config?dryRun=true`),
      {
        method: 'PUT',
        body: JSON.stringify(payload),
      },
    ),

  reorder: (ids: string[]) =>
    apiRequest<{ ok: boolean }>(u('api/glash/plugins/order'), {
      method: 'PUT',
      body: JSON.stringify({ ids }),
    }),

  executeAction: (pluginId: string, actionId: string, payload: Record<string, unknown> = {}) =>
    apiRequest<PluginActionResult>(
      u(`api/glash/plugins/installed/${encodeURIComponent(pluginId)}/action`),
      {
        method: 'POST',
        body: JSON.stringify({ actionId, payload }),
      },
    ),

  getView: (pluginId: string) =>
    apiRequest<ViewSpec>(
      u(`api/glash/plugins/installed/${encodeURIComponent(pluginId)}/view`),
    ),

  getLogs: (pluginId: string, limit = 120, signal?: AbortSignal) =>
    apiRequest<{ items: PluginLogEntry[] }>(
      u(`api/glash/plugins/installed/${encodeURIComponent(pluginId)}/logs?limit=${limit}`),
      { signal },
    ),

  clearLogs: (pluginId: string) =>
    apiRequest<{ ok: boolean }>(
      u(`api/glash/plugins/installed/${encodeURIComponent(pluginId)}/logs`),
      { method: 'DELETE' },
    ),
};
