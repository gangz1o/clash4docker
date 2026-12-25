import type { RuleSetBinding } from '@/types/rulesets';

export type AppMode = 'setup' | 'managed' | 'readonly';

export type NavSection =
  | 'overview'
  | 'proxies'
  | 'profiles'
  | 'rules'
  | 'activity'
  | 'settings';

export interface AuthStatus {
  authEnabled: boolean;
  authenticated: boolean;
  initialized: boolean;
  mode: AppMode;
  readOnly: boolean;
  version: string;
}

export interface MihomoStatus {
  running: boolean;
  pid: number;
  version: string;
  variant?: 'official' | 'smart' | string;
  startedAt?: string;
  lastError?: string;
}

export interface EffectivePorts {
  http: number;
  socks: number;
  mixed: number;
}

export interface RuntimeSummary {
  dnsEnabled: boolean;
  dnsEnhancedMode?: string;
  proxyAuth: boolean;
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
    smartModel?: boolean;
  };
  hooksCount: number;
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

export type ProfileType = 'subscription' | 'local';
export type ProxyStrategy = 'auto' | 'direct' | 'local' | 'external';

export interface Profile {
  id: string;
  name: string;
  type: ProfileType;
  url?: string;
  cron?: string;
  userAgent?: string;
  proxyStrategy?: ProxyStrategy;
  externalProxy?: string;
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
  general: {
    mode: string;
    allowLan: boolean | null;
    ipv6: boolean | null;
    logLevel: string;
  };
  ports: {
    httpPort: number;
    socksPort: number;
    mixedPort: number;
  };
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
    autoRoute: boolean;
    autoRedirect: boolean;
    autoDetectInterface: boolean;
    strictRoute: boolean;
    mtu: number;
  };
  geodata: {
    autoUpdateCron: string;
    lastUpdatedAt?: string;
  };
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
  comment?: string;
}

export interface Overrides {
  prependRules: CustomRule[];
  ruleSets: RuleSetBinding[];
  yamlOverride: string;
}

export interface ProxyItemSummary {
  name: string;
  type: string;
  server: string;
  port: number;
  yaml: string;
  customized: boolean;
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
  secret: string;
  profileName: string;
  profileType: ProfileType;
  subUrl: string;
  subCron: string;
  userAgent: string;
  externalProxy: string;
  rawYaml: string;
  allowLan: boolean;
  httpPort: number;
  socksPort: number;
  mixedPort: number;
}
