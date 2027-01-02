import { apiRequest, apiUrl } from '@/api/http';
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
import type { ModeSwitchResult } from '@/types/ops';
import type { CoreUpdateInfo, CoreUpgradeResult } from '@/types/mihomo';
import type {
  ConnectivityReport,
  EgressReport,
  GeoLookupResponse,
  PurityReport,
} from '@/types/network';
import type {
  RuleProviderInspectResult,
  RuleProviderSearchResult,
  RuleSetBrowseResult,
  RuleSetSource,
} from '@/types/rulesets';

const u = (path: string) => apiUrl(path);

export const glashApi = {
  authStatus: () => apiRequest<AuthStatus>(u('api/glash/auth/status')),
  login: (secret: string) =>
    apiRequest<{ ok: boolean }>(u('api/glash/auth/login'), {
      method: 'POST',
      body: JSON.stringify({ secret }),
    }),
  logout: () =>
    apiRequest<{ ok: boolean }>(u('api/glash/auth/logout'), { method: 'POST' }),
  completeSetup: (req: SetupRequest) =>
    apiRequest<Overview>(u('api/glash/setup'), {
      method: 'POST',
      body: JSON.stringify(req),
    }),
  restoreSetupBackup: (bundle: Record<string, unknown>, setupToken?: string) =>
    apiRequest<Overview>(u('api/glash/setup/restore'), {
      method: 'POST',
      body: JSON.stringify({ bundle, setupToken: setupToken?.trim() || undefined }),
    }),

  overview: (signal?: AbortSignal) => apiRequest<Overview>(u('api/glash/overview'), { signal }),
  getProxyIcons: () => apiRequest<{ icons: Record<string, string> }>(u('api/glash/ui-icons')),
  setProxyIcon: (name: string, icon: string) =>
    apiRequest<{ icons: Record<string, string> }>(u('api/glash/ui-icons'), {
      method: 'PUT',
      body: JSON.stringify({ name, icon }),
    }),
  events: (limit = 100) =>
    apiRequest<{ items: AuditEvent[] }>(u(`api/glash/events?limit=${limit}`)),

  getSettings: () => apiRequest<Settings>(u('api/glash/settings')),
  saveSettings: (settings: Settings) =>
    apiRequest<Settings>(u('api/glash/settings'), {
      method: 'PUT',
      body: JSON.stringify(settings),
    }),
  switchMode: (mode: string, closeConnections?: boolean) =>
    apiRequest<ModeSwitchResult>(u('api/glash/mode'), {
      method: 'POST',
      body: JSON.stringify(
        closeConnections === undefined ? { mode } : { mode, closeConnections },
      ),
    }),

  getOverrides: (signal?: AbortSignal) => apiRequest<Overrides>(u('api/glash/overrides'), { signal }),
  saveOverrides: (overrides: Overrides) =>
    apiRequest<Overrides>(u('api/glash/overrides'), {
      method: 'PUT',
      body: JSON.stringify(overrides),
    }),
  previewOverrides: (overrides: Overrides, validate: boolean, profileId = '') =>
    apiRequest<{ yaml: string; valid: boolean; scriptLogs?: string[] }>(
      u('api/glash/overrides/preview'),
      {
        method: 'POST',
        body: JSON.stringify({ overrides, validate, profileId: profileId || undefined }),
      },
    ),
  getRuntimeConfig: () => apiRequest<{ yaml: string }>(u('api/glash/runtime-config')),

  getInventory: (signal?: AbortSignal) => apiRequest<Inventory>(u('api/glash/inventory'), { signal }),
  saveProxy: (originalName: string, yaml: string, addToGroups: string[] = []) =>
    apiRequest<Inventory>(u('api/glash/inventory/proxies'), {
      method: 'PUT',
      body: JSON.stringify({ originalName, yaml, addToGroups }),
    }),
  deleteProxy: (name: string) =>
    apiRequest<Inventory>(u('api/glash/inventory/proxies'), {
      method: 'DELETE',
      body: JSON.stringify({ name }),
    }),
  resetProxy: (name: string) =>
    apiRequest<Inventory>(u('api/glash/inventory/proxies/reset'), {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),
  saveGroup: (originalName: string, yaml: string) =>
    apiRequest<Inventory>(u('api/glash/inventory/groups'), {
      method: 'PUT',
      body: JSON.stringify({ originalName, yaml }),
    }),
  deleteGroup: (name: string) =>
    apiRequest<Inventory>(u('api/glash/inventory/groups'), {
      method: 'DELETE',
      body: JSON.stringify({ name }),
    }),
  resetGroup: (name: string) =>
    apiRequest<Inventory>(u('api/glash/inventory/groups/reset'), {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),

  getRuleSetSources: () =>
    apiRequest<{ sources: RuleSetSource[] }>(u('api/glash/rulesets/sources')),
  browseRuleSets: (source: string, query: string, refresh = false, limit = 80, signal?: AbortSignal) =>
    apiRequest<RuleSetBrowseResult>(
      u(`api/glash/rulesets/browse?source=${encodeURIComponent(source)}&q=${encodeURIComponent(query)}&refresh=${refresh}&limit=${limit}`),
      { signal },
    ),
  previewRuleSet: (url: string) =>
    apiRequest<{ content: string; totalLines: number }>(
      u(`api/glash/rulesets/preview?url=${encodeURIComponent(url)}`),
    ),
  inspectRuleProvider: (name: string, query = '', offset = 0, limit = 100, signal?: AbortSignal) =>
    apiRequest<RuleProviderInspectResult>(
      u(`api/glash/rulesets/provider?name=${encodeURIComponent(name)}&q=${encodeURIComponent(query)}&offset=${offset}&limit=${limit}`),
      { signal },
    ),
  searchRuleProviders: (query: string, samples = 5) =>
    apiRequest<RuleProviderSearchResult>(
      u(`api/glash/rulesets/provider-search?q=${encodeURIComponent(query)}&samples=${samples}`),
    ),

  getProfiles: () => apiRequest<ProfilesState>(u('api/glash/profiles')),
  createProfile: (profile: Partial<Profile>, rawYaml: string, activate: boolean) =>
    apiRequest<Profile>(u('api/glash/profiles'), {
      method: 'POST',
      body: JSON.stringify({ profile, rawYaml, activate }),
    }),
  updateProfile: (id: string, profile: Partial<Profile>, rawYaml: string, activate: boolean) =>
    apiRequest<Profile>(u(`api/glash/profiles/${encodeURIComponent(id)}`), {
      method: 'PUT',
      body: JSON.stringify({ profile, rawYaml, activate }),
    }),
  deleteProfile: (id: string) =>
    apiRequest<{ ok: boolean }>(u(`api/glash/profiles/${encodeURIComponent(id)}`), {
      method: 'DELETE',
    }),
  getProfileContent: (id: string, signal?: AbortSignal) =>
    apiRequest<{ content: string }>(u(`api/glash/profiles/${encodeURIComponent(id)}/content`), { signal }),
  activateProfile: (id: string) =>
    apiRequest<{ ok: boolean }>(u(`api/glash/profiles/${encodeURIComponent(id)}/activate`), {
      method: 'POST',
    }),
  refreshProfile: (id: string, strategy?: ProxyStrategy) =>
    apiRequest<ProfilesState>(u(`api/glash/profiles/${encodeURIComponent(id)}/refresh`), {
      method: 'POST',
      body: JSON.stringify({ strategy: strategy ?? '' }),
    }),
  refreshActiveProfile: () =>
    apiRequest<{ ok: boolean }>(u('api/glash/profiles/refresh-active'), { method: 'POST' }),

  listSnapshots: () => apiRequest<{ items: SnapshotMeta[] }>(u('api/glash/snapshots')),
  getSnapshotContent: (id: string) =>
    apiRequest<{ id: string; content: string }>(u(`api/glash/snapshots/${encodeURIComponent(id)}`)),
  rollbackSnapshot: (id: string) =>
    apiRequest<{ ok: boolean }>(u(`api/glash/snapshots/${encodeURIComponent(id)}/rollback`), {
      method: 'POST',
    }),

  startMihomo: () =>
    apiRequest<Overview>(u('api/glash/maintenance/start'), { method: 'POST' }),
  stopMihomo: () =>
    apiRequest<Overview>(u('api/glash/maintenance/stop'), { method: 'POST' }),
  restartMihomo: () =>
    apiRequest<Overview>(u('api/glash/maintenance/restart'), { method: 'POST' }),
  updateGeodata: () =>
    apiRequest<Overview>(u('api/glash/maintenance/geodata'), { method: 'POST' }),
  checkCoreUpdate: (force = false, signal?: AbortSignal) =>
    apiRequest<CoreUpdateInfo>(
      u(`api/glash/maintenance/core/check${force ? '?force=1' : ''}`),
      { signal },
    ),
  upgradeCore: () =>
    apiRequest<CoreUpgradeResult>(u('api/glash/maintenance/core/update'), {
      method: 'POST',
    }),
  networkEgress: (refresh = false, signal?: AbortSignal) =>
    apiRequest<EgressReport>(u(`api/glash/network/egress${refresh ? '?refresh=1' : ''}`), { signal }),
  networkConnectivity: (refresh = false, signal?: AbortSignal) =>
    apiRequest<ConnectivityReport>(
      u(`api/glash/network/connectivity${refresh ? '?refresh=1' : ''}`),
      { signal },
    ),
  networkPurity: (ip?: string, refresh = false, signal?: AbortSignal) => {
    const params = new URLSearchParams();
    if (ip) params.set('ip', ip);
    if (refresh) params.set('refresh', '1');
    const qs = params.toString();
    return apiRequest<PurityReport>(u(`api/glash/network/purity${qs ? `?${qs}` : ''}`), { signal });
  },
  lookupGeoIP: (ips: string[], signal?: AbortSignal) =>
    apiRequest<GeoLookupResponse>(u('api/glash/network/geoip'), {
      method: 'POST',
      body: JSON.stringify({ ips }),
      signal,
    }),
  getAutoSwitch: (signal?: AbortSignal) => apiRequest<AutoSwitchStatus>(u('api/glash/autoswitch'), { signal }),
  saveAutoSwitchPolicy: (policy: Partial<AutoSwitchPolicy>) =>
    apiRequest<{ policy: AutoSwitchPolicy; status: AutoSwitchStatus }>(
      u('api/glash/autoswitch/policies'),
      { method: 'PUT', body: JSON.stringify(policy) },
    ),
  deleteAutoSwitchPolicy: (id: string) =>
    apiRequest<AutoSwitchStatus>(
      u(`api/glash/autoswitch/policies/${encodeURIComponent(id)}`),
      { method: 'DELETE' },
    ),
  runAutoSwitchPolicy: (id: string, dryRun = false) =>
    apiRequest<AutoSwitchRunResult>(
      u(`api/glash/autoswitch/policies/${encodeURIComponent(id)}/run${dryRun ? '?dryRun=1' : ''}`),
      { method: 'POST' },
    ),
  exportBackup: () => apiRequest<Record<string, unknown>>(u('api/glash/maintenance/backup')),
  importBackup: (bundle: Record<string, unknown>) =>
    apiRequest<Overview>(u('api/glash/maintenance/backup'), {
      method: 'POST',
      body: JSON.stringify(bundle),
    }),
};
