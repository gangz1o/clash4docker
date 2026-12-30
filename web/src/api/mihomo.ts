import { apiRequest, apiUrl } from '@/api/http';
import type {
  MihomoConfig,
  ProxiesResponse,
  ProxyProvidersResponse,
  RuleProvidersResponse,
  RulesResponse,
} from '@/types/mihomo';
import type { DnsQueryResponse } from '@/types/network';

function base(backendId: string): string {
  return apiUrl(`api/glash/mihomo/${encodeURIComponent(backendId || 'local')}`);
}

export const mihomoApi = {
  getConfigs: (backendId: string, signal?: AbortSignal) =>
    apiRequest<MihomoConfig>(`${base(backendId)}/configs`, { signal }),

  patchConfigs: (backendId: string, patch: Record<string, unknown>) =>
    apiRequest<void>(`${base(backendId)}/configs`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),

  getProxies: (backendId: string, signal?: AbortSignal) =>
    apiRequest<ProxiesResponse>(`${base(backendId)}/proxies`, { signal }),

  selectProxy: (backendId: string, group: string, name: string) =>
    apiRequest<void>(`${base(backendId)}/proxies/${encodeURIComponent(group)}`, {
      method: 'PUT',
      body: JSON.stringify({ name }),
    }),

  testProxyDelay: (backendId: string, name: string, testUrl = 'https://www.gstatic.com/generate_204', timeout = 5000) =>
    apiRequest<{ delay: number }>(
      `${base(backendId)}/proxies/${encodeURIComponent(name)}/delay?url=${encodeURIComponent(testUrl)}&timeout=${timeout}`,
    ),

  testGroupDelay: (backendId: string, group: string, testUrl = 'https://www.gstatic.com/generate_204', timeout = 5000) =>
    apiRequest<Record<string, number>>(
      `${base(backendId)}/group/${encodeURIComponent(group)}/delay?url=${encodeURIComponent(testUrl)}&timeout=${timeout}`,
    ),

  getProxyProviders: (backendId: string, signal?: AbortSignal) =>
    apiRequest<ProxyProvidersResponse>(`${base(backendId)}/providers/proxies`, { signal }),

  updateProxyProvider: (backendId: string, name: string) =>
    apiRequest<void>(`${base(backendId)}/providers/proxies/${encodeURIComponent(name)}`, {
      method: 'PUT',
    }),

  getRules: (backendId: string, signal?: AbortSignal) =>
    apiRequest<RulesResponse>(`${base(backendId)}/rules`, { signal }),

  getRuleProviders: (backendId: string, signal?: AbortSignal) =>
    apiRequest<RuleProvidersResponse>(`${base(backendId)}/providers/rules`, { signal }),

  updateRuleProvider: (backendId: string, name: string, signal?: AbortSignal) =>
    apiRequest<void>(`${base(backendId)}/providers/rules/${encodeURIComponent(name)}`, {
      method: 'PUT',
      signal,
    }),

  closeConnection: (backendId: string, id: string) =>
    apiRequest<void>(`${base(backendId)}/connections/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  closeAllConnections: (backendId: string) =>
    apiRequest<void>(`${base(backendId)}/connections`, {
      method: 'DELETE',
    }),

  flushFakeIP: (backendId: string) =>
    apiRequest<void>(`${base(backendId)}/cache/fakeip/flush`, {
      method: 'POST',
    }),

  flushDNS: (backendId: string) =>
    apiRequest<void>(`${base(backendId)}/cache/dns/flush`, {
      method: 'POST',
    }),

  queryDNS: (backendId: string, name: string, type: 'A' | 'AAAA' = 'A') =>
    apiRequest<DnsQueryResponse>(
      `${base(backendId)}/dns/query?name=${encodeURIComponent(name)}&type=${encodeURIComponent(type)}`,
    ),
};
