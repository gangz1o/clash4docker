import { apiRequest, apiUrl } from '@/api/http';
import type {
  HomeEndpoint,
  HomeExportBundle,
  HomeExportChannel,
  HomeGatewayConfig,
  HomeGatewayStatus,
} from '@/types/home';

export const homeApi = {
  getStatus: (refresh = false, signal?: AbortSignal) =>
    apiRequest<HomeGatewayStatus>(apiUrl(`api/glash/home${refresh ? '?refresh=1' : ''}`), { signal }),

  saveConfig: (config: HomeGatewayConfig) =>
    apiRequest<HomeGatewayStatus>(apiUrl('api/glash/home'), {
      method: 'PUT',
      body: JSON.stringify(config),
    }),

  saveEndpoint: (endpoint: Partial<HomeEndpoint>) =>
    apiRequest<HomeGatewayStatus>(apiUrl('api/glash/home/endpoints'), {
      method: 'PUT',
      body: JSON.stringify(endpoint),
    }),

  deleteEndpoint: (id: string) =>
    apiRequest<HomeGatewayStatus>(apiUrl('api/glash/home/endpoints'), {
      method: 'DELETE',
      body: JSON.stringify({ id }),
    }),

  toggleEndpoint: (id: string, enabled: boolean) =>
    apiRequest<HomeGatewayStatus>(apiUrl('api/glash/home/endpoints/toggle'), {
      method: 'POST',
      body: JSON.stringify({ id, enabled }),
    }),

  rotateEndpoint: (id: string) =>
    apiRequest<HomeGatewayStatus>(apiUrl('api/glash/home/endpoints/rotate'), {
      method: 'POST',
      body: JSON.stringify({ id }),
    }),

  rotateRelayToken: () =>
    apiRequest<HomeGatewayStatus>(apiUrl('api/glash/home/relay/rotate-token'), {
      method: 'POST',
    }),

  exportEndpoint: (
    id: string,
    channel: HomeExportChannel = 'auto',
    host = '',
    port = 0,
    signal?: AbortSignal,
  ) => {
    const params = new URLSearchParams({ id, channel });
    if (host.trim()) params.set('host', host.trim());
    if (port > 0) params.set('port', String(port));
    return apiRequest<HomeExportBundle>(apiUrl(`api/glash/home/export?${params.toString()}`), { signal });
  },
};
