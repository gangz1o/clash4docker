import type { ParsedNodeSummary } from '@/types/chains';

export interface ModeSwitchResult {
  ok: boolean;
  mode: string;
  persisted: boolean;
  connectionsClosed: boolean;
}

export interface DiagnosticHint {
  level: 'info' | 'warn' | 'error';
  code: string;
  title: string;
  message: string;
}

export interface NetworkDiagnostics {
  networkMode: 'host' | 'bridge' | 'none' | 'unknown' | string;
  inContainer?: boolean;
  hostPid?: boolean;
  ipv4Forward: boolean;
  ipv6Forward: boolean;
  hasNftables: boolean;
  hasIptables: boolean;
  port53Occupied: boolean;
  hostIps: string[];
  hints: DiagnosticHint[];
}

export interface SnifferSettings {
  override: boolean;
  enable: boolean;
  forceDnsMapping: boolean;
  parsePureIp: boolean;
  overrideDestination: boolean;
  sniffHttp: boolean;
  sniffTls: boolean;
  sniffQuic: boolean;
  skipDomain: string[];
}

export interface SmartSettings {
  override: boolean;
  useLightgbm: boolean;
  collectData: boolean;
  strategy: string;
}

export type NotifyChannelType = 'webhook' | 'telegram' | 'bark' | 'wecom' | 'feishu';

export interface NotifyChannel {
  id: string;
  name: string;
  type: NotifyChannelType;
  enabled: boolean;
  url?: string;
  token?: string;
  chatId?: string;
  secret?: string;
}

export interface NotifyEventConfig {
  coreCrash: boolean;
  subFail: boolean;
  autoSwitch: boolean;
  webdavFail?: boolean;
  subExpireDays: number;
  trafficPercent: number;
}

export interface NotifySettings {
  enabled: boolean;
  channels: NotifyChannel[];
  events: NotifyEventConfig;
}

export interface DeviceAlias {
  ip: string;
  name: string;
  note?: string;
  target?: string;
}

export interface TrafficBucket {
  key: string;
  upload: number;
  download: number;
}

export interface EntityUsage {
  key: string;
  upload: number;
  download: number;
  connections: number;
  lastSeen: string;
}

export interface TelemetrySnapshot {
  updatedAt: string;
  totalUpload: number;
  totalDownload: number;
  hourly: TrafficBucket[];
  daily: TrafficBucket[];
  topClients: EntityUsage[];
  topProxies: EntityUsage[];
  topRules: EntityUsage[];
}

export interface DNSAnswer {
  name: string;
  type: number;
  TTL: number;
  data: string;
}

export interface DNSQueryResult {
  Status: number;
  Answer?: DNSAnswer[];
}

export interface RuleMatchInput {
  host: string;
  ip: string;
  port: number;
  srcPort?: number;
  srcIp: string;
  process: string;
}

export interface RuleMatchResult {
  matched: boolean;
  ruleIndex: number;
  rule: string;
  ruleType: string;
  payload: string;
  target: string;
  matchedEntry?: string;
  note?: string;
}

export interface ShareLinkParseResult {
  yaml: string;
  converted: boolean;
  count: number;
  nodes?: ParsedNodeSummary[];
  warnings?: string[];
}

export interface AutoUpdateSettings {
  autoUpdateApp: boolean;
  autoUpdateCore: boolean;
  cron: string;
  watchtowerUrl?: string;
  watchtowerToken?: string;
}

export interface AppUpdateInfo {
  currentVersion: string;
  bundledVersion: string;
  latestVersion: string;
  updateAvailable: boolean;
  releaseUrl?: string;
  downloadUrl?: string;
  releaseNotes?: string;
  publishedAt?: string;
  assetName?: string;
  assetSize?: number;
  platform: string;
  managedBy?: 'desktop-app' | 'android-apk' | 'openwrt-pkg' | 'merlin-pkg' | string;
  upgradeMode?: 'self-update' | 'installer' | 'android-apk' | 'external' | string;
  binaryPath: string;
  source: 'bundled' | 'managed' | string;
  canUpgrade: boolean;
  upgradeBlocked?: string;
  requiresImageRebuild?: boolean;
  watchtowerConfigured: boolean;
  imageTag: string;
  checkedAt: string;
  checkSource?: string;
}

export interface AppUpgradeResult {
  upgraded: boolean;
  restarting: boolean;
  method: 'self-update' | 'desktop-installer' | 'android-apk' | 'watchtower' | 'noop' | string;
  previousVersion: string;
  targetVersion: string;
  downloadedPath?: string;
  message?: string;
  appUpdate?: AppUpdateInfo;
}

export type MCPAccessMode = 'readonly' | 'standard' | 'full';

export interface MCPSettings {
  enabled: boolean;
  token: string;
  accessMode: MCPAccessMode;
  exposePlugins: boolean;
}

export interface MCPToolSummary {
  name: string;
  description: string;
  tier: MCPAccessMode;
  readOnly: boolean;
  plugin?: boolean;
}

export interface MCPPromptArgument {
  name: string;
  description?: string;
  required?: boolean;
}

export interface MCPPromptDef {
  name: string;
  description?: string;
  arguments?: MCPPromptArgument[];
}

export interface MCPAuditEvent {
  time: string;
  level: 'info' | 'warn' | 'error';
  category: string;
  message: string;
}

export interface MCPInfoSummary {
  enabled: boolean;
  endpoint: string;
  suggestedEndpoints?: string[];
  accessMode: MCPAccessMode;
  exposePlugins: boolean;
  readOnlyHost: boolean;
  activeSessions: number;
  toolCount: number;
  promptCount: number;
  resourceCount: number;
  tools: MCPToolSummary[];
  prompts: MCPPromptDef[];
  recentEvents: MCPAuditEvent[];
}
