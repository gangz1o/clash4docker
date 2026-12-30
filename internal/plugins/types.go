package plugins

import (
	"context"
	"time"
)

const (
	DefaultOfficialRepoID     = "official"
	DefaultOfficialRepoName   = "Glash 官方插件仓"
	DefaultOfficialRepoURL    = "https://github.com/gangz1o/glash-plugins"
	DefaultOfficialRepoBranch = "main"

	// Capability identifiers declared in plugin.json.
	CapCompile = "compile"
	CapCron    = "cron"
	CapAction  = "action"
	CapNotify  = "notify"
	CapView    = "view"

	// Permission identifiers declared in plugin.json and granted by the user.
	PermStorage          = "storage"
	PermNotify           = "notify"
	PermMihomoRead       = "mihomo:read"
	PermMihomoSelect     = "mihomo:select"
	PermHTTP             = "http"
	PermHTTPLan          = "http:lan"
	PermProxyHTTP        = "proxy_http"
	PermConfigAddProxies = "config:add_proxies"

	// Trust tiers for plugin repositories.
	TrustOfficial = "official"
	TrustAlliance = "alliance"
	TrustCustom   = "custom"

	// Resource caps protecting low-RAM / small-flash routers (OpenWrt / Merlin).
	MaxManifestBytes  = 64 * 1024
	MaxScriptBytes    = 512 * 1024
	MaxIconBytes      = 128 * 1024
	MaxReadmeBytes    = 128 * 1024
	MaxKVBytes        = 256 * 1024
	MaxLogEntries     = 200
	MaxLogLineBytes   = 2048
	MaxHTTPRespBytes  = 1024 * 1024
	MaxHTTPRequests   = 30
	MaxProxyHTTPReqs  = 120
	MaxNotifyPerRun   = 5
	MaxConcurrentRuns = 2
)

// DefaultPluginStatsURL can be injected at build time via:
// -ldflags "-X github.com/gangz1o/clash4docker/internal/plugins.DefaultPluginStatsURL=https://..."
// Kept empty in public source so private Worker endpoints are never committed to Git.
var DefaultPluginStatsURL = ""

var validPermissions = map[string]bool{
	PermStorage:          true,
	PermNotify:           true,
	PermMihomoRead:       true,
	PermMihomoSelect:     true,
	PermHTTP:             true,
	PermHTTPLan:          true,
	PermProxyHTTP:        true,
	PermConfigAddProxies: true,
}

var highRiskPermissions = map[string]bool{
	PermMihomoSelect:     true,
	PermConfigAddProxies: true,
	PermHTTPLan:          true,
}

var validCapabilities = map[string]bool{
	CapCompile: true,
	CapCron:    true,
	CapAction:  true,
	CapNotify:  true,
	CapView:    true,
}

func IsValidPermission(p string) bool { return validPermissions[p] }
func IsHighRiskPermission(p string) bool { return highRiskPermissions[p] }
func IsValidCapability(c string) bool { return validCapabilities[c] }

type ConfigFieldOption struct {
	Label string `yaml:"label" json:"label"`
	Value string `yaml:"value" json:"value"`
}

type ConfigField struct {
	Key         string              `yaml:"key" json:"key"`
	Label       string              `yaml:"label" json:"label"`
	Type        string              `yaml:"type" json:"type"` // string | password | number | boolean | textarea | select | multiselect | tags | cron | proxy_group_select | proxy_select | profile_select
	Description string              `yaml:"description,omitempty" json:"description,omitempty"`
	Placeholder string              `yaml:"placeholder,omitempty" json:"placeholder,omitempty"`
	Default     any                 `yaml:"default,omitempty" json:"default,omitempty"`
	Required    bool                `yaml:"required,omitempty" json:"required,omitempty"`
	Secret      bool                `yaml:"secret,omitempty" json:"secret,omitempty"`
	Min         *float64            `yaml:"min,omitempty" json:"min,omitempty"`
	Max         *float64            `yaml:"max,omitempty" json:"max,omitempty"`
	Options     []ConfigFieldOption `yaml:"options,omitempty" json:"options,omitempty"`
}

type ActionSpec struct {
	ID          string `yaml:"id" json:"id"`
	Label       string `yaml:"label" json:"label"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Confirm     string `yaml:"confirm,omitempty" json:"confirm,omitempty"`
}

type Manifest struct {
	ID              string            `yaml:"id" json:"id"`
	Name            string            `yaml:"name" json:"name"`
	Description     string            `yaml:"description" json:"description"`
	Icon            string            `yaml:"icon,omitempty" json:"icon,omitempty"`
	Author          string            `yaml:"author" json:"author"`
	AuthorURL       string            `yaml:"author_url,omitempty" json:"authorUrl,omitempty"`
	Homepage        string            `yaml:"homepage,omitempty" json:"homepage,omitempty"`
	Version         string            `yaml:"version" json:"version"`
	MinGlashVersion string            `yaml:"min_glash_version,omitempty" json:"minGlashVersion,omitempty"`
	Labels          []string          `yaml:"labels,omitempty" json:"labels,omitempty"`
	Capabilities    []string          `yaml:"capabilities" json:"capabilities"`
	Permissions     []string          `yaml:"permissions,omitempty" json:"permissions,omitempty"`
	DefaultCron     string            `yaml:"default_cron,omitempty" json:"defaultCron,omitempty"`
	Actions         []ActionSpec      `yaml:"actions,omitempty" json:"actions,omitempty"`
	History         map[string]string `yaml:"history,omitempty" json:"history,omitempty"`
	ConfigSchema    []ConfigField     `yaml:"config_schema,omitempty" json:"configSchema,omitempty"`
}

func (m Manifest) HasCapability(capName string) bool {
	for _, c := range m.Capabilities {
		if c == capName {
			return true
		}
	}
	return false
}

func (m Manifest) HasPermission(perm string) bool {
	for _, p := range m.Permissions {
		if p == perm {
			return true
		}
	}
	return false
}

type RegistryEntry struct {
	Manifest
	MainPath   string `json:"mainPath,omitempty"`
	ReadmePath string `json:"readmePath,omitempty"`
	IconPath   string `json:"iconPath,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
}

type RegistryDocument struct {
	SchemaVersion int             `json:"schemaVersion"`
	RepoName      string          `json:"repoName,omitempty"`
	Description   string          `json:"description,omitempty"`
	UpdatedAt     string          `json:"updatedAt,omitempty"`
	Plugins       []RegistryEntry `json:"plugins"`
}

type AllianceRepoEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Branch      string `json:"branch"`
	Description string `json:"description,omitempty"`
	Author      string `json:"author,omitempty"`
	AuthorURL   string `json:"authorUrl,omitempty"`
}

type AllianceDocument struct {
	SchemaVersion int                 `json:"schemaVersion"`
	UpdatedAt     string              `json:"updatedAt,omitempty"`
	Repos         []AllianceRepoEntry `json:"repos"`
}

type RepoConfig struct {
	ID          string `yaml:"id" json:"id"`
	Name        string `yaml:"name" json:"name"`
	URL         string `yaml:"url" json:"url"`
	Branch      string `yaml:"branch" json:"branch"`
	Trust       string `yaml:"trust" json:"trust"` // official | alliance | custom
	Enabled     bool   `yaml:"enabled" json:"enabled"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Author      string `yaml:"author,omitempty" json:"author,omitempty"`
	AuthorURL   string `yaml:"author_url,omitempty" json:"authorUrl,omitempty"`
}

type InstalledPlugin struct {
	ID                 string         `yaml:"id" json:"id"`
	RepoID             string         `yaml:"repo_id" json:"repoId"`
	RepoName           string         `yaml:"repo_name,omitempty" json:"repoName,omitempty"`
	RepoURL            string         `yaml:"repo_url" json:"repoUrl"`
	RepoBranch         string         `yaml:"repo_branch" json:"repoBranch"`
	RepoTrust          string         `yaml:"repo_trust" json:"repoTrust"`
	Enabled            bool           `yaml:"enabled" json:"enabled"`
	Order              int            `yaml:"order" json:"order"`
	Manifest           Manifest       `yaml:"manifest" json:"manifest"`
	Settings           map[string]any `yaml:"settings,omitempty" json:"settings,omitempty"`
	Cron               string         `yaml:"cron,omitempty" json:"cron,omitempty"`
	GrantedPermissions []string       `yaml:"granted_permissions,omitempty" json:"grantedPermissions,omitempty"`
	SHA256             string         `yaml:"sha256,omitempty" json:"sha256,omitempty"`
	InstalledAt        time.Time      `yaml:"installed_at" json:"installedAt,omitzero"`
	UpdatedAt          time.Time      `yaml:"updated_at" json:"updatedAt,omitzero"`
	LastRunAt          time.Time      `yaml:"last_run_at,omitempty" json:"lastRunAt,omitzero"`
	LastRunStatus      string         `yaml:"last_run_status,omitempty" json:"lastRunStatus,omitempty"` // ok | error
	LastRunError       string         `yaml:"last_run_error,omitempty" json:"lastRunError,omitempty"`
	LastRunDurationMs  int64          `yaml:"last_run_duration_ms,omitempty" json:"lastRunDurationMs,omitempty"`
	// Enriched dynamically (not persisted):
	LatestVersion string `yaml:"-" json:"latestVersion,omitempty"`
	HasUpdate     bool   `yaml:"-" json:"hasUpdate,omitempty"`
	HasLocalIcon  bool   `yaml:"-" json:"hasLocalIcon,omitempty"`
}

func (p InstalledPlugin) EffectivePermission(perm string) bool {
	if !p.Manifest.HasPermission(perm) {
		return false
	}
	for _, g := range p.GrantedPermissions {
		if g == perm {
			return true
		}
	}
	return false
}

type PluginState struct {
	Repos            []RepoConfig      `yaml:"repos" json:"repos"`
	StatsURL         string            `yaml:"stats_url,omitempty" json:"statsUrl,omitempty"`
	TelemetryEnabled *bool             `yaml:"telemetry_enabled,omitempty" json:"telemetryEnabled,omitempty"`
	Installed        []InstalledPlugin `yaml:"installed" json:"installed"`
}

func (s PluginState) IsTelemetryEnabled() bool {
	if s.TelemetryEnabled == nil {
		return true
	}
	return *s.TelemetryEnabled
}

type MarketPluginItem struct {
	ID               string   `json:"id"`
	RepoID           string   `json:"repoId"`
	RepoName         string   `json:"repoName"`
	RepoURL          string   `json:"repoUrl"`
	RepoBranch       string   `json:"repoBranch"`
	RepoTrust        string   `json:"repoTrust"`
	Manifest         Manifest `json:"manifest"`
	IconPath         string   `json:"iconPath,omitempty"`
	MainPath         string   `json:"mainPath,omitempty"`
	ReadmePath       string   `json:"readmePath,omitempty"`
	SHA256           string   `json:"sha256,omitempty"`
	UpdatedAt        string   `json:"updatedAt,omitempty"`
	Downloads        int64    `json:"downloads"`
	Installed        bool     `json:"installed"`
	InstalledVersion string   `json:"installedVersion,omitempty"`
	HasUpdate        bool     `json:"hasUpdate"`
	Enabled          bool     `json:"enabled"`
}

type MarketBrowseResult struct {
	Items        []MarketPluginItem `json:"items"`
	Total        int                `json:"total"`
	Labels       []string           `json:"labels"`
	Repos        []RepoConfig       `json:"repos"`
	RepoErrors   map[string]string  `json:"repoErrors,omitempty"`
	StatsEnabled bool               `json:"statsEnabled"`
	FetchedAt    time.Time          `json:"fetchedAt,omitzero"`
}

type MarketDetailResult struct {
	Item   MarketPluginItem `json:"item"`
	Readme string           `json:"readme"`
	Source string           `json:"source"`
}

type ViewStat struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint,omitempty"`
	Tone  string `json:"tone,omitempty"` // neutral | ok | info | warn | err
}

type ViewAlert struct {
	Tone string `json:"tone,omitempty"` // info | ok | warn | err
	Text string `json:"text"`
}

type ViewCell struct {
	Text  string `json:"text"`
	Badge string `json:"badge,omitempty"` // ok | info | warn | err | muted
	Mono  bool   `json:"mono,omitempty"`
}

type ViewTable struct {
	Title   string       `json:"title,omitempty"`
	Columns []string     `json:"columns"`
	Rows    [][]ViewCell `json:"rows"`
}

type ViewSpec struct {
	UpdatedAt string       `json:"updatedAt,omitempty"`
	Summary   []ViewStat   `json:"summary,omitempty"`
	Alerts    []ViewAlert  `json:"alerts,omitempty"`
	Tables    []ViewTable  `json:"tables,omitempty"`
	Actions   []ActionSpec `json:"actions,omitempty"`
}

type ActionResult struct {
	OK          bool     `json:"ok"`
	Message     string   `json:"message,omitempty"`
	RefreshView bool     `json:"refreshView,omitempty"`
	DurationMs  int64    `json:"durationMs"`
	Logs        []string `json:"logs,omitempty"`
}

type LogEntry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Hook    string    `json:"hook"`
	Message string    `json:"message"`
}

type NotifyPayload struct {
	Category  string `json:"category"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

type BackupState struct {
	Repos            []RepoConfig          `json:"repos,omitempty"`
	StatsURL         string                `json:"statsUrl,omitempty"`
	TelemetryEnabled *bool                 `json:"telemetryEnabled,omitempty"`
	Installed        []BackupInstalledItem `json:"installed,omitempty"`
}

type BackupInstalledItem struct {
	ID                 string         `json:"id"`
	RepoID             string         `json:"repoId"`
	RepoURL            string         `json:"repoUrl"`
	RepoBranch         string         `json:"repoBranch"`
	Enabled            bool           `json:"enabled"`
	Order              int            `json:"order"`
	Settings           map[string]any `json:"settings,omitempty"`
	Cron               string         `json:"cron,omitempty"`
	GrantedPermissions []string       `json:"grantedPermissions,omitempty"`
}

// HostBridge decouples internal/plugins from app/mihomo/autoswitch/notify internals.
type HostBridge interface {
	GithubMirror() string
	LocalProxyURL() string
	IsMihomoRunning() bool
	GetMihomoStatus() map[string]any
	GetMihomoProxies(ctx context.Context) (map[string]any, error)
	TestProxyDelay(ctx context.Context, name, testURL string, timeoutMs int) (int, error)
	SelectProxy(ctx context.Context, group, node string) error
	WithIsolatedNodeProxy(ctx context.Context, nodeName string, fn func(proxyURL string) error) error
	SendNotify(ctx context.Context, fromPluginID, title, message, level, key string, cooldown time.Duration) error
	AuditLog(level, category, msg string)
}
