export type WebDAVProxyMode = 'auto' | 'direct' | 'local';

export interface WebDAVSyncScope {
  profiles: boolean;
  overrides: boolean;
  autoSwitch: boolean;
  proxyIcons: boolean;
  plugins: boolean;
  dnsAndSniffer: boolean;
  notify: boolean;
  generalAndPorts: boolean;
  tunAndHome: boolean;
  securityAndMcp: boolean;
}

export interface WebDAVSyncState {
  lastSyncAt?: string;
  lastSyncDirection?: string;
  lastSyncError?: string;
  lastSyncedHash?: string;
  lastSyncedRevision?: number;
  lastRemoteDevice?: string;
  lastRemoteUpdatedAt?: string;
  lastBackupAt?: string;
  lastBackupFile?: string;
  lastBackupError?: string;
}

export interface WebDAVConfig {
  enabled: boolean;
  url: string;
  username: string;
  password: string;
  remoteDir: string;
  deviceName: string;
  proxyMode: WebDAVProxyMode;
  insecureSkipVerify?: boolean;
  encryptionEnabled: boolean;
  encryptionPass: string;
  scope: WebDAVSyncScope;
  autoSyncCron: string;
  autoPushOnChange: boolean;
  autoPushDebounce: number;
  autoBackupCron: string;
  maxBackups: number;
  state?: WebDAVSyncState;
}

export interface WebDAVBundleSummary {
  profileCount: number;
  ruleCount: number;
  ruleSetCount: number;
  chainCount: number;
  autoSwitchCount: number;
  pluginCount: number;
}

export interface WebDAVSyncManifest {
  schemaVersion: number;
  revision: number;
  contentHash: string;
  payloadFile: string;
  encrypted: boolean;
  updatedAt: string;
  sourceDevice: string;
  sourceOs: string;
  appVersion: string;
  scope: WebDAVSyncScope;
  summary: WebDAVBundleSummary;
}

export interface WebDAVRemoteBackupItem {
  name: string;
  path: string;
  size: number;
  lastModified?: string;
  encrypted: boolean;
  deviceName?: string;
}

export type WebDAVSyncStatusState =
  | 'unconfigured'
  | 'remote_empty'
  | 'in_sync'
  | 'local_ahead'
  | 'remote_ahead'
  | 'conflict'
  | 'error';

export interface WebDAVStatusReport {
  config: WebDAVConfig;
  syncStatus: WebDAVSyncStatusState;
  statusMessage?: string;
  localHash: string;
  localSummary: WebDAVBundleSummary;
  remote?: WebDAVSyncManifest | null;
  backups?: WebDAVRemoteBackupItem[];
  probeError?: string;
  platform: string;
  readOnly: boolean;
}

export interface WebDAVSyncResult {
  action: 'push' | 'pull' | 'noop' | 'conflict' | string;
  message: string;
  status: WebDAVStatusReport;
}

export interface WebDAVRemoteCatalog {
  syncManifest?: WebDAVSyncManifest | null;
  backups: WebDAVRemoteBackupItem[];
}

export interface SetupWebDAVRequest {
  url: string;
  username: string;
  password: string;
  remoteDir: string;
  proxyMode?: WebDAVProxyMode;
  insecureSkipVerify?: boolean;
  encryptionPass?: string;
  target?: string;
  mode?: 'scoped' | 'full';
  saveConfig?: boolean;
  deviceName?: string;
  setupToken?: string;
}

export interface WebDAVProviderPreset {
  id: string;
  label: string;
  url: string;
  matchHost: string;
  readyToUse?: boolean;
  defaultProxyMode: WebDAVProxyMode;
  userLabel: string;
  userPlaceholder: string;
  passLabel: string;
  passPlaceholder: string;
  hint: string;
}
