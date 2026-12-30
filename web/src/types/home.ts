export type HomeProtocol = 'snell' | 'shadowsocks' | 'vless' | 'hysteria2';
export type HomeRouteMode = 'lan_only' | 'home_direct' | 'full_rules' | 'custom_group';
export type HomeExportChannel = 'auto' | 'ddns' | 'direct_v6' | 'relay' | 'tailscale' | 'lan';

export interface HomeEndpoint {
  id: string;
  name: string;
  enabled: boolean;
  protocol: HomeProtocol;
  listen?: string;
  port: number;
  routeMode: HomeRouteMode;
  targetGroup?: string;
  allowedLans?: string[];
  udp: boolean;

  psk?: string;
  snellVersion?: number;

  cipher?: string;
  password?: string;

  uuid?: string;
  flow?: string;
  realityDest?: string;
  realitySni?: string;
  realityPrivateKey?: string;
  realityPublicKey?: string;
  realityShortId?: string;

  hy2Password?: string;
  hy2Sni?: string;
  hy2Obfs?: string;
  hy2ObfsPassword?: string;
  hy2UpMbps?: number;
  hy2DownMbps?: number;
  hy2CertSha256?: string;
}

export interface HomeTailscaleConfig {
  coexistGuard: boolean;
  directRules: boolean;
  socketPath?: string;
  controlUrl?: string;
  advertiseRoutes?: string[];
}

export interface HomeRelayMapping {
  endpointId: string;
  remotePort: number;
}

export interface HomeRelayConfig {
  enabled: boolean;
  serverAddr?: string;
  publicHost?: string;
  token?: string;
  certFingerprint?: string;
  serverName?: string;
  insecureSkipVerify?: boolean;
  mappings: HomeRelayMapping[];
}

export interface HomeGatewayConfig {
  publicHost?: string;
  publicIpv6Host?: string;
  endpoints: HomeEndpoint[];
  tailscale: HomeTailscaleConfig;
  relay: HomeRelayConfig;
}

export interface TailscaleStatus {
  available: boolean;
  detectionSource: 'localapi' | 'interface' | 'none' | string;
  socketPath?: string;
  backendState?: string;
  online: boolean;
  selfHostname?: string;
  dnsName?: string;
  tailscaleIpv4?: string;
  tailscaleIpv6?: string;
  tailscaleIps?: string[];
  authUrl?: string;
  tailnetName?: string;
  magicDnsSuffix?: string;
  peerCount: number;
  onlinePeerCount: number;
  advertisedRoutes?: string[];
  isExitNode: boolean;
  error?: string;
}

export interface RelayTunnelTarget {
  id: string;
  endpointId: string;
  localAddr: string;
  remotePort: number;
  transport: string;
}

export interface RelayClientStatus {
  enabled: boolean;
  state: 'disabled' | 'connecting' | 'connected' | 'error' | string;
  serverAddr?: string;
  connectedAt?: string;
  lastHeartbeatAt?: string;
  latencyMs: number;
  activeTcpStreams: number;
  activeUdpSessions: number;
  bytesTx: number;
  bytesRx: number;
  reconnectCount: number;
  lastError?: string;
  tunnels?: RelayTunnelTarget[];
}

export interface HomeGatewayStatus {
  config: HomeGatewayConfig;
  tailscale: TailscaleStatus;
  relay: RelayClientStatus;
  detectedLanSubnets: string[];
  detectedPublicIpv4?: string;
  detectedPublicIpv6?: string;
  hostLanIps: string[];
  networkMode: string;
  tailscaleCommands: Record<string, string>;
  relayCommands: Record<string, string>;
}

export interface HomeExportBundle {
  endpointId: string;
  endpointName: string;
  protocol: HomeProtocol | string;
  channel: string;
  host: string;
  port: number;
  shareUri?: string;
  qrPayload: string;
  qrLabel: string;
  surgeLine?: string;
  surgeNote?: string;
  clashYaml: string;
  clashRules: string[];
  surgeRules: string[];
  warnings?: string[];
}
