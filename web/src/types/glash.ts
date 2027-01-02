import type { AutoUpdateSettings, MCPSettings, NetworkDiagnostics, NotifySettings, SmartSettings, SnifferSettings } from '@/types/ops';
import type { RuleSetBinding } from '@/types/rulesets';

export type AppMode = 'setup' | 'managed' | 'readonly';
export type NavSection = 'overview' | 'proxies' | 'profiles' | 'rules' | 'plugins' | 'activity' | 'settings';

export interface AuthStatus {
  authEnabled: boolean;
  authenticated: boolean;
  initialized: boolean;
  mode: AppMode;
  readOnly: boolean;
  version: string;
  setupTokenRequired?: boolean;
}

export interface MihomoStatus {
  running: boolean;
  pid: number;
  version: string;
  variant?: 'official' | 'smart' | string;
  startedAt?: string;
  lastError?: string;
  restartCount?: number;
  manualStopped?: boolean;
  autoRestartPaused?: boolean;
  recentStderr?: string[];
}

export interface EffectivePorts {
  http: number;
  socks: number;
  mixed: number;
  redir?: number;
  tproxy?: number;
}

export interface RuntimeSummary {
  dnsEnabled: boolean;
  dnsEnhancedMode?: string;
  proxyAuth: boolean;
  snifferEnabled?: boolean;
  redirPort?: number;
  tproxyPort?: number;
}

export interface DiagnosticsReport {
  configDirWritable: boolean;
  tunDevicePresent: boolean;
  hasNetAdmin: boolean;
  tunReady: boolean;
  geodata: {
    geoipMetadb: boolean;
    geositeDat: boolean;
    countryMmdb: boolean;
    asnMmdb?: boolean;
    smartModel?: boolean;
  };
  hooksCount: number;
  network?: NetworkDiagnostics;
}

export interface BackendSummary {
  id: string;
  name: string;
  url: string;
  local: boolean;
}

export interface SubscriptionUserInfo {
  upload: number;
  download: number;
  total: number;
  expire: number;
}

export type ProfileType = 'subscription' | 'local' | 'composite';
export type ProfileSourceFormat = '' | 'yaml' | 'nodes';
export type ProxyStrategy = 'auto' | 'direct' | 'local' | 'external';
export type OverrideMode = 'global' | 'isolated' | 'merged';

export interface Profile {
  id: string;
  name: string;
  type: ProfileType;
  url?: string;
  cron?: string;
  userAgent?: string;
  proxyStrategy?: ProxyStrategy;
  externalProxy?: string;
  sourceIds?: string[];
  sourceFormat?: ProfileSourceFormat;
  nodeCount?: number;
  overrideMode?: OverrideMode;
  updatedAt?: string;
  lastStatus?: string;
  lastError?: string;
  sizeBytes?: number;
  userInfo?: SubscriptionUserInfo | null;
}

export interface ProfilesState {
  activeId: string;
  items: Profile[];
}

export interface Overview {
  version: string;
  mode: AppMode;
  readOnly: boolean;
  initialized: boolean;
  authEnabled: boolean;
  activeProfile?: Profile | null;
  mihomo: MihomoStatus;
  ports: EffectivePorts;
  runtime?: RuntimeSummary;
  diagnostics: DiagnosticsReport;
  remoteBackends: BackendSummary[];
}

export interface RemoteBackend {
  id: string;
  name: string;
  url: string;
  secret?: string;
}

export interface Settings {
  initialized: boolean;
  secret: string;
  general: { mode: string; allowLan: boolean | null; ipv6: boolean | null; logLevel: string; closeConnectionsOnModeSwitch?: boolean };
  ports: { httpPort: number; socksPort: number; mixedPort: number; redirPort?: number; tproxyPort?: number };
  authentication: string[];
  dns: {
    override: boolean;
    listen: string;
    preferH3: boolean;
    useHosts: boolean;
    useSystemHosts: boolean;
    respectRules: boolean;
    ipv6: boolean;
    enhancedMode: string;
    fakeIpRange: string;
    fakeIpFilter: string[];
    defaultNameserver: string[];
    nameserver: string[];
    fallback: string[];
    proxyServerNameserver: string[];
    nameserverPolicy: Record<string, string>;
    fallbackFilterGeoip: boolean;
    fallbackFilterCode: string;
    fallbackFilterIpcidr: string[];
  };
  tun: {
    managed: boolean;
    enable: boolean;
    stack: string;
    device?: string;
    autoRoute: boolean;
    autoRedirect: boolean;
    autoDetectInterface: boolean;
    strictRoute: boolean;
    mtu: number;
    routeExcludeAddress?: string[];
    excludeInterface?: string[];
  };
  sniffer?: SnifferSettings;
  smart?: SmartSettings;
  geodata: { autoUpdateCron: string; lastUpdatedAt?: string; githubMirror?: string };
  autoUpdate?: AutoUpdateSettings;
  notify?: NotifySettings;
  mcp?: MCPSettings;
  remoteBackends: RemoteBackend[];
  legacyEnvImported: boolean;
  forceUnifiedDelayAndTcpConcurrent: boolean;
}

export interface CustomRule {
  id: string;
  enabled: boolean;
  type: string;
  payload: string;
  target: string;
  noResolve?: boolean;
  comment?: string;
}

export interface Overrides {
  prependRules: CustomRule[];
  ruleSets: RuleSetBinding[];
  yamlOverride: string;
  scriptEnabled?: boolean;
  script?: string;
}

export interface ProxyItemSummary {
  name: string;
  type: string;
  server: string;
  port: number;
  yaml: string;
  customized: boolean;
  chainId?: string;
  chainRole?: 'exit' | 'internal';
}

export interface GroupItemSummary {
  name: string;
  type: string;
  proxies: string[];
  use: string[];
  url?: string;
  interval?: number;
  tolerance?: number;
  yaml: string;
  customized: boolean;
}

export interface Inventory {
  proxies: ProxyItemSummary[];
  groups: GroupItemSummary[];
  deletedProxies: string[];
  deletedGroups: string[];
}

export interface SnapshotMeta {
  id: string;
  reason: string;
  createdAt: string;
  sizeBytes: number;
}

export interface AuditEvent {
  time: string;
  level: 'info' | 'warn' | 'error';
  category: string;
  message: string;
}

export interface SetupRequest {
  skip?: boolean;
  secret?: string;
  setupToken?: string;
  profileName?: string;
  profileType?: ProfileType;
  subUrl?: string;
  subCron?: string;
  userAgent?: string;
  externalProxy?: string;
  rawYaml?: string;
  allowLan?: boolean;
  httpPort?: number;
  socksPort?: number;
  mixedPort?: number;
}
