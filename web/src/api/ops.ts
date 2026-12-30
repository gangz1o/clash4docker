import { apiRequest, apiUrl } from '@/api/http';
import type { ChainStatusItem, ProfileNodeCatalogEntry, ProxyChain } from '@/types/chains';
import type { Inventory, Overrides, Overview } from '@/types/glash';
import type {
  AppUpdateInfo,
  AppUpgradeResult,
  DNSQueryResult,
  DeviceAlias,
  MCPInfoSummary,
  MCPSettings,
  NotifyChannel,
  RuleMatchInput,
  RuleMatchResult,
  ShareLinkParseResult,
  TelemetrySnapshot,
} from '@/types/ops';

export const opsApi = {
  parseShareLinks: (raw: string) =>
    apiRequest<ShareLinkParseResult>(apiUrl('api/glash/profiles/parse-links'), {
      method: 'POST',
      body: JSON.stringify({ raw }),
    }),

  getProfileNodeCatalog: () =>
    apiRequest<{ items: ProfileNodeCatalogEntry[] }>(apiUrl('api/glash/profiles/node-catalog')),

  getChains: () =>
    apiRequest<{ items: ChainStatusItem[] }>(apiUrl('api/glash/inventory/chains')),

  saveChain: (chain: Partial<ProxyChain>) =>
    apiRequest<{ items: ChainStatusItem[]; inventory: Inventory }>(
      apiUrl('api/glash/inventory/chains'),
      { method: 'PUT', body: JSON.stringify(chain) },
    ),

  toggleChain: (id: string, enabled: boolean) =>
    apiRequest<{ items: ChainStatusItem[]; inventory: Inventory }>(
      apiUrl('api/glash/inventory/chains/toggle'),
      { method: 'POST', body: JSON.stringify({ id, enabled }) },
    ),

  deleteChain: (id: string) =>
    apiRequest<{ items: ChainStatusItem[]; inventory: Inventory }>(
      apiUrl('api/glash/inventory/chains'),
      { method: 'DELETE', body: JSON.stringify({ id }) },
    ),

  getScopedOverrides: (profileId = '', signal?: AbortSignal) =>
    apiRequest<Overrides>(
      apiUrl(`api/glash/overrides${profileId ? `?profileId=${encodeURIComponent(profileId)}` : ''}`),
      { signal },
    ),

  saveScopedOverrides: (overrides: Overrides, profileId = '') =>
    apiRequest<Overrides>(
      apiUrl(`api/glash/overrides${profileId ? `?profileId=${encodeURIComponent(profileId)}` : ''}`),
      {
        method: 'PUT',
        body: JSON.stringify(overrides),
      },
    ),

  queryDns: (name: string, type = 'A') =>
    apiRequest<DNSQueryResult>(
      apiUrl(`api/glash/tools/dns-query?name=${encodeURIComponent(name)}&type=${encodeURIComponent(type)}`),
    ),

  matchRule: (input: RuleMatchInput) =>
    apiRequest<RuleMatchResult>(apiUrl('api/glash/tools/rule-match'), {
      method: 'POST',
      body: JSON.stringify(input),
    }),

  getTelemetry: (signal?: AbortSignal) => apiRequest<TelemetrySnapshot>(apiUrl('api/glash/telemetry'), { signal }),
  resetTelemetry: () =>
    apiRequest<TelemetrySnapshot>(apiUrl('api/glash/telemetry'), { method: 'DELETE' }),

  listDevices: (signal?: AbortSignal) => apiRequest<{ items: DeviceAlias[] }>(apiUrl('api/glash/devices'), { signal }),
  saveDevice: (device: DeviceAlias) =>
    apiRequest<{ items: DeviceAlias[] }>(apiUrl('api/glash/devices'), {
      method: 'PUT',
      body: JSON.stringify(device),
    }),
  deleteDevice: (ip: string) =>
    apiRequest<{ items: DeviceAlias[] }>(apiUrl('api/glash/devices'), {
      method: 'DELETE',
      body: JSON.stringify({ ip }),
    }),

  testNotifyChannel: (channel: NotifyChannel) =>
    apiRequest<{ ok: boolean }>(apiUrl('api/glash/notify/test'), {
      method: 'POST',
      body: JSON.stringify(channel),
    }),

  updateSmartModel: () =>
    apiRequest<Overview>(apiUrl('api/glash/maintenance/smart-model'), { method: 'POST' }),

  checkAppUpdate: (force = false) =>
    apiRequest<AppUpdateInfo>(
      apiUrl(`api/glash/maintenance/app/check${force ? '?force=1' : ''}`),
    ),

  upgradeApp: () =>
    apiRequest<AppUpgradeResult>(apiUrl('api/glash/maintenance/app/update'), {
      method: 'POST',
    }),

  triggerWatchtower: () =>
    apiRequest<AppUpgradeResult>(apiUrl('api/glash/maintenance/app/watchtower'), {
      method: 'POST',
    }),

  getMcpInfo: () => apiRequest<MCPInfoSummary>(apiUrl('api/glash/mcp/info')),

  rotateMcpToken: () =>
    apiRequest<{ mcp: MCPSettings }>(apiUrl('api/glash/mcp/rotate-token'), {
      method: 'POST',
    }),
};
