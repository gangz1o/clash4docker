import { apiRequest } from '@/api/http';
import type {
  AuditEvent,
  AuthStatus,
  Inventory,
  Overrides,
  Overview,
  Profile,
  ProfilesState,
  ProxyStrategy,
  Settings,
  SetupRequest,
  SnapshotMeta,
} from '@/types/glash';
import type {
  AutoSwitchPolicy,
  AutoSwitchRunResult,
  AutoSwitchStatus,
} from '@/types/autoswitch';
import type { CoreUpdateInfo, CoreUpgradeResult } from '@/types/mihomo';
import type {
  ConnectivityReport,
  EgressReport,
  PurityReport,
} from '@/types/network';
import type {
  RuleProviderInspectResult,
  RuleProviderSearchResult,
  RuleSetBrowseResult,
  RuleSetSource,
} from '@/types/rulesets';

export const glashApi = {
  authStatus: () => apiRequest<AuthStatus>('/api/glash/auth/status'),
  login: (secret: string) =>
    apiRequest<{ ok: boolean }>('/api/glash/auth/login', {
      method: 'POST',
      body: JSON.stringify({ secret }),
    }),
  logout: () =>
    apiRequest<{ ok: boolean }>('/api/glash/auth/logout', { method: 'POST' }),
  completeSetup: (req: SetupRequest) =>
    apiRequest<Overview>('/api/glash/setup', {
      method: 'POST',
      body: JSON.stringify(req),
    }),

  overview: () => apiRequest<Overview>('/api/glash/overview'),
  getProxyIcons: () => apiRequest<{ icons: Record<string, string> }>('/api/glash/ui-icons'),
  setProxyIcon: (name: string, icon: string) =>
    apiRequest<{ icons: Record<string, string> }>('/api/glash/ui-icons', {
      method: 'PUT',
      body: JSON.stringify({ name, icon }),
    }),
  events: (limit = 100) =>
    apiRequest<{ items: AuditEvent[] }>(`/api/glash/events?limit=${limit}`),

  getSettings: () => apiRequest<Settings>('/api/glash/settings'),
  saveSettings: (settings: Settings) =>
    apiRequest<Settings>('/api/glash/settings', {
      method: 'PUT',
      body: JSON.stringify(settings),
    }),

  getOverrides: () => apiRequest<Overrides>('/api/glash/overrides'),
  saveOverrides: (overrides: Overrides) =>
    apiRequest<Overrides>('/api/glash/overrides', {
      method: 'PUT',
      body: JSON.stringify(overrides),
    }),
  previewOverrides: (overrides: Overrides, validate: boolean) =>
    apiRequest<{ yaml: string; valid: boolean }>('/api/glash/overrides/preview', {
      method: 'POST',
      body: JSON.stringify({ overrides, validate }),
    }),
  getRuntimeConfig: () => apiRequest<{ yaml: string }>('/api/glash/runtime-config'),

  getInventory: () => apiRequest<Inventory>('/api/glash/inventory'),
  saveProxy: (originalName: string, yaml: string, addToGroups: string[] = []) =>
    apiRequest<Inventory>('/api/glash/inventory/proxies', {
      method: 'PUT',
      body: JSON.stringify({ originalName, yaml, addToGroups }),
    }),
  deleteProxy: (name: string) =>
    apiRequest<Inventory>('/api/glash/inventory/proxies', {
      method: 'DELETE',
      body: JSON.stringify({ name }),
    }),
  resetProxy: (name: string) =>
    apiRequest<Inventory>('/api/glash/inventory/proxies/reset', {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),
  saveGroup: (originalName: string, yaml: string) =>
    apiRequest<Inventory>('/api/glash/inventory/groups', {
      method: 'PUT',
      body: JSON.stringify({ originalName, yaml }),
    }),
  deleteGroup: (name: string) =>
    apiRequest<Inventory>('/api/glash/inventory/groups', {
      method: 'DELETE',
      body: JSON.stringify({ name }),
    }),
  resetGroup: (name: string) =>
    apiRequest<Inventory>('/api/glash/inventory/groups/reset', {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),

  getRuleSetSources: () =>
    apiRequest<{ sources: RuleSetSource[] }>('/api/glash/rulesets/sources'),
  browseRuleSets: (source: string, query: string, refresh = false, limit = 80) =>
    apiRequest<RuleSetBrowseResult>(
      `/api/glash/rulesets/browse?source=${encodeURIComponent(source)}&q=${encodeURIComponent(query)}&refresh=${refresh}&limit=${limit}`,
    ),
  previewRuleSet: (url: string) =>
    apiRequest<{ content: string; totalLines: number }>(
      `/api/glash/rulesets/preview?url=${encodeURIComponent(url)}`,
    ),
  inspectRuleProvider: (name: string, query = '', offset = 0, limit = 100) =>
    apiRequest<RuleProviderInspectResult>(
      `/api/glash/rulesets/provider?name=${encodeURIComponent(name)}&q=${encodeURIComponent(query)}&offset=${offset}&limit=${limit}`,
    ),
  searchRuleProviders: (query: string, samples = 5) =>
    apiRequest<RuleProviderSearchResult>(
      `/api/glash/rulesets/provider-search?q=${encodeURIComponent(query)}&samples=${samples}`,
    ),

  getProfiles: () => apiRequest<ProfilesState>('/api/glash/profiles'),
  createProfile: (profile: Partial<Profile>, rawYaml: string, activate: boolean) =>
    apiRequest<Profile>('/api/glash/profiles', {
      method: 'POST',
      body: JSON.stringify({ profile, rawYaml, activate }),
    }),
  updateProfile: (id: string, profile: Partial<Profile>, rawYaml: string, activate: boolean) =>
    apiRequest<Profile>(`/api/glash/profiles/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify({ profile, rawYaml, activate }),
    }),
  deleteProfile: (id: string) =>
    apiRequest<{ ok: boolean }>(`/api/glash/profiles/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  getProfileContent: (id: string) =>
    apiRequest<{ content: string }>(`/api/glash/profiles/${encodeURIComponent(id)}/content`),
  activateProfile: (id: string) =>
    apiRequest<{ ok: boolean }>(`/api/glash/profiles/${encodeURIComponent(id)}/activate`, {
      method: 'POST',
    }),
  refreshProfile: (id: string, strategy?: ProxyStrategy) =>
    apiRequest<ProfilesState>(`/api/glash/profiles/${encodeURIComponent(id)}/refresh`, {
      method: 'POST',
      body: JSON.stringify({ strategy: strategy ?? '' }),
    }),
  refreshActiveProfile: () =>
    apiRequest<{ ok: boolean }>('/api/glash/profiles/refresh-active', { method: 'POST' }),

  listSnapshots: () => apiRequest<{ items: SnapshotMeta[] }>('/api/glash/snapshots'),
  getSnapshotContent: (id: string) =>
    apiRequest<{ id: string; content: string }>(`/api/glash/snapshots/${encodeURIComponent(id)}`),
  rollbackSnapshot: (id: string) =>
    apiRequest<{ ok: boolean }>(`/api/glash/snapshots/${encodeURIComponent(id)}/rollback`, {
      method: 'POST',
    }),

  startMihomo: () =>
    apiRequest<Overview>('/api/glash/maintenance/start', { method: 'POST' }),
  stopMihomo: () =>
    apiRequest<Overview>('/api/glash/maintenance/stop', { method: 'POST' }),
  restartMihomo: () =>
    apiRequest<Overview>('/api/glash/maintenance/restart', { method: 'POST' }),
  updateGeodata: () =>
    apiRequest<Overview>('/api/glash/maintenance/geodata', { method: 'POST' }),
  checkCoreUpdate: (force = false) =>
    apiRequest<CoreUpdateInfo>(
      `/api/glash/maintenance/core/check${force ? '?force=1' : ''}`,
    ),
  upgradeCore: () =>
    apiRequest<CoreUpgradeResult>('/api/glash/maintenance/core/update', {
      method: 'POST',
    }),
  networkEgress: (refresh = false) =>
    apiRequest<EgressReport>(`/api/glash/network/egress${refresh ? '?refresh=1' : ''}`),
  networkConnectivity: (refresh = false) =>
    apiRequest<ConnectivityReport>(
      `/api/glash/network/connectivity${refresh ? '?refresh=1' : ''}`,
    ),
  networkPurity: (ip?: string, refresh = false) => {
    const params = new URLSearchParams();
    if (ip) params.set('ip', ip);
    if (refresh) params.set('refresh', '1');
    const qs = params.toString();
    return apiRequest<PurityReport>(`/api/glash/network/purity${qs ? `?${qs}` : ''}`);
  },
  getAutoSwitch: () => apiRequest<AutoSwitchStatus>('/api/glash/autoswitch'),
  saveAutoSwitchPolicy: (policy: Partial<AutoSwitchPolicy>) =>
    apiRequest<{ policy: AutoSwitchPolicy; status: AutoSwitchStatus }>(
      '/api/glash/autoswitch/policies',
      { method: 'PUT', body: JSON.stringify(policy) },
    ),
  deleteAutoSwitchPolicy: (id: string) =>
    apiRequest<AutoSwitchStatus>(
      `/api/glash/autoswitch/policies/${encodeURIComponent(id)}`,
      { method: 'DELETE' },
    ),
  runAutoSwitchPolicy: (id: string, dryRun = false) =>
    apiRequest<AutoSwitchRunResult>(
      `/api/glash/autoswitch/policies/${encodeURIComponent(id)}/run${dryRun ? '?dryRun=1' : ''}`,
      { method: 'POST' },
    ),
  exportBackup: () => apiRequest<Record<string, unknown>>('/api/glash/maintenance/backup'),
  importBackup: (bundle: Record<string, unknown>) =>
    apiRequest<Overview>('/api/glash/maintenance/backup', {
      method: 'POST',
      body: JSON.stringify(bundle),
    }),
};
