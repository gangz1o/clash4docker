import { apiRequest, apiUrl } from '@/api/http';
import type { Overrides, Overview } from '@/types/glash';
import type {
  AppUpdateInfo,
  AppUpgradeResult,
  DNSQueryResult,
  DeviceAlias,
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

  getScopedOverrides: (profileId = '') =>
    apiRequest<Overrides>(
      apiUrl(`api/glash/overrides${profileId ? `?profileId=${encodeURIComponent(profileId)}` : ''}`),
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

  getTelemetry: () => apiRequest<TelemetrySnapshot>(apiUrl('api/glash/telemetry')),
  resetTelemetry: () =>
    apiRequest<TelemetrySnapshot>(apiUrl('api/glash/telemetry'), { method: 'DELETE' }),

  listDevices: () => apiRequest<{ items: DeviceAlias[] }>(apiUrl('api/glash/devices')),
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
};
