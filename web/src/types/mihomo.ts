import type { Overview } from '@/types/glash';

export interface MihomoConfig {
  port: number;
  'socks-port': number;
  'mixed-port': number;
  'allow-lan': boolean;
  mode: 'rule' | 'global' | 'direct' | string;
  'log-level': string;
  ipv6?: boolean;
  tun?: {
    enable: boolean;
    stack?: string;
  };
}

export interface ProxyHistoryEntry {
  time: string;
  delay: number;
}

export interface ProxyExtraEntry {
  alive?: boolean;
  history?: ProxyHistoryEntry[];
}

export interface ProxyNode {
  name: string;
  type: string;
  now?: string;
  all?: string[];
  udp?: boolean;
  alive?: boolean;
  history?: ProxyHistoryEntry[];
  extra?: Record<string, ProxyExtraEntry>;
}

export interface ProxiesResponse {
  proxies: Record<string, ProxyNode>;
}

export interface ProxyProvider {
  name: string;
  type: string;
  vehicleType: string;
  updatedAt?: string;
  proxies: ProxyNode[];
  subscriptionInfo?: {
    Upload?: number;
    Download?: number;
    Total?: number;
    Expire?: number;
  };
}

export interface ProxyProvidersResponse {
  providers: Record<string, ProxyProvider>;
}

export interface RuleEntry {
  type: string;
  payload: string;
  proxy: string;
  size?: number;
}

export interface RulesResponse {
  rules: RuleEntry[];
}

export interface RuleProvider {
  name: string;
  type: string;
  behavior: string;
  format?: string;
  vehicleType: string;
  ruleCount: number;
  updatedAt?: string;
}

export interface RuleProvidersResponse {
  providers: Record<string, RuleProvider>;
}

export interface TrafficTick {
  up: number;
  down: number;
}

export interface MemoryTick {
  inuse: number;
  oslimit: number;
}

export interface ConnectionMetadata {
  network: string;
  type: string;
  sourceIP: string;
  sourcePort: string;
  destinationIP: string;
  destinationPort: string;
  host: string;
  processPath?: string;
  sniffHost?: string;
}

export interface ConnectionItem {
  id: string;
  metadata: ConnectionMetadata;
  upload: number;
  download: number;
  start: string;
  chains: string[];
  rule: string;
  rulePayload: string;
}

export interface ConnectionsSnapshot {
  downloadTotal: number;
  uploadTotal: number;
  connections: ConnectionItem[] | null;
  memory?: number;
}

export interface KernelLogLine {
  type: 'debug' | 'info' | 'warning' | 'error' | string;
  payload: string;
  receivedAt: string;
}

export interface CoreUpdateInfo {
  variant?: 'official' | 'smart' | string;
  smartModelInstalled?: boolean;
  currentVersion: string;
  latestVersion: string;
  updateAvailable: boolean;
  releaseUrl?: string;
  releaseNotes?: string;
  publishedAt?: string;
  assetName?: string;
  assetSize?: number;
  platform: string;
  binaryPath: string;
  source: 'bundled' | 'managed' | string;
  canUpgrade: boolean;
  upgradeBlocked?: string;
  checkedAt: string;
  checkSource?: string;
}

export interface CoreUpgradeResult {
  upgraded: boolean;
  previousVersion: string;
  currentVersion: string;
  overview: Overview;
  coreUpdate: CoreUpdateInfo;
}
