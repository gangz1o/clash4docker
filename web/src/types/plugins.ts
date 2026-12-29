export type PluginTrust = 'official' | 'alliance' | 'custom';
export type PluginCapability = 'compile' | 'cron' | 'action' | 'notify' | 'view';
export type PluginSortBy = 'downloads' | 'updated' | 'name';

export interface ConfigFieldOption {
  label: string;
  value: string;
}

export type ConfigFieldType =
  | 'string'
  | 'password'
  | 'number'
  | 'boolean'
  | 'textarea'
  | 'select'
  | 'multiselect'
  | 'tags'
  | 'cron'
  | 'proxy_group_select'
  | 'proxy_select'
  | 'profile_select';

export interface ConfigField {
  key: string;
  label: string;
  type: ConfigFieldType;
  description?: string;
  placeholder?: string;
  default?: unknown;
  required?: boolean;
  secret?: boolean;
  min?: number;
  max?: number;
  options?: ConfigFieldOption[];
}

export interface ActionSpec {
  id: string;
  label: string;
  description?: string;
  confirm?: string;
}

export interface PluginManifest {
  id: string;
  name: string;
  description: string;
  icon?: string;
  author: string;
  authorUrl?: string;
  homepage?: string;
  version: string;
  minGlashVersion?: string;
  labels?: string[];
  capabilities: PluginCapability[];
  permissions?: string[];
  defaultCron?: string;
  actions?: ActionSpec[];
  history?: Record<string, string>;
  configSchema?: ConfigField[];
}

export interface RepoConfig {
  id: string;
  name: string;
  url: string;
  branch: string;
  trust: PluginTrust;
  enabled: boolean;
  description?: string;
  author?: string;
  authorUrl?: string;
}

export interface AllianceRepoEntry {
  id: string;
  name: string;
  url: string;
  branch: string;
  description?: string;
  author?: string;
  authorUrl?: string;
}

export interface MarketPluginItem {
  id: string;
  repoId: string;
  repoName: string;
  repoUrl: string;
  repoBranch: string;
  repoTrust: PluginTrust;
  manifest: PluginManifest;
  iconPath?: string;
  mainPath?: string;
  readmePath?: string;
  sha256?: string;
  updatedAt?: string;
  downloads: number;
  installed: boolean;
  installedVersion?: string;
  hasUpdate: boolean;
  enabled: boolean;
}

export interface MarketBrowseResult {
  items: MarketPluginItem[];
  total: number;
  labels: string[];
  repos: RepoConfig[];
  repoErrors?: Record<string, string>;
  statsEnabled: boolean;
  fetchedAt: string;
}

export interface MarketDetailResult {
  item: MarketPluginItem;
  readme: string;
  source: string;
}

export interface InstalledPlugin {
  id: string;
  repoId: string;
  repoName?: string;
  repoUrl: string;
  repoBranch: string;
  repoTrust: PluginTrust;
  enabled: boolean;
  order: number;
  manifest: PluginManifest;
  settings?: Record<string, unknown>;
  cron?: string;
  grantedPermissions?: string[];
  sha256?: string;
  installedAt: string;
  updatedAt: string;
  lastRunAt?: string;
  lastRunStatus?: 'ok' | 'error' | '';
  lastRunError?: string;
  lastRunDurationMs?: number;
  latestVersion?: string;
  hasUpdate?: boolean;
  hasLocalIcon?: boolean;
}

export interface PluginReposState {
  repos: RepoConfig[];
  statsUrl: string;
  telemetryEnabled: boolean;
}

export interface ViewStat {
  label: string;
  value: string;
  hint?: string;
  tone?: 'neutral' | 'ok' | 'info' | 'warn' | 'err';
}

export interface ViewAlert {
  tone?: 'info' | 'ok' | 'warn' | 'err';
  text: string;
}

export interface ViewCell {
  text: string;
  badge?: 'ok' | 'info' | 'warn' | 'err' | 'muted';
  mono?: boolean;
}

export interface ViewTable {
  title?: string;
  columns: string[];
  rows: ViewCell[][];
}

export interface ViewSpec {
  updatedAt?: string;
  summary?: ViewStat[];
  alerts?: ViewAlert[];
  tables?: ViewTable[];
  actions?: ActionSpec[];
}

export interface PluginActionResult {
  ok: boolean;
  message?: string;
  refreshView?: boolean;
  durationMs: number;
  logs?: string[];
}

export interface PluginLogEntry {
  time: string;
  level: string;
  hook: string;
  message: string;
}

export interface PluginDryRunPreview {
  yaml: string;
  valid: boolean;
  scriptLogs?: string[];
}

export interface PermissionUpgradePayload {
  code: 'PERMISSION_UPGRADE_REQUIRED';
  newVersion: string;
  newPermissions: string[];
  error: string;
}
