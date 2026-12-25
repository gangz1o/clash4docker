package config

import "time"

type AppMode string

const (
	AppModeSetup    AppMode = "setup"
	AppModeManaged  AppMode = "managed"
	AppModeReadOnly AppMode = "readonly"
)

type Settings struct {
	Initialized                     bool            `yaml:"initialized" json:"initialized"`
	Secret                          string          `yaml:"secret" json:"secret"`
	General                         GeneralSettings `yaml:"general" json:"general"`
	Ports                           PortSettings    `yaml:"ports" json:"ports"`
	Authentication                  []string        `yaml:"authentication" json:"authentication"`
	DNS                             DNSSettings     `yaml:"dns" json:"dns"`
	TUN                             TUNSettings     `yaml:"tun" json:"tun"`
	Geodata                         GeodataSettings `yaml:"geodata" json:"geodata"`
	RemoteBackends                  []RemoteBackend `yaml:"remote_backends" json:"remoteBackends"`
	LegacyEnvImported               bool            `yaml:"legacy_env_imported" json:"legacyEnvImported"`
	ForceUnifiedDelayAndTCPConcurr  bool            `yaml:"force_unified_delay_and_tcp_concurrent" json:"forceUnifiedDelayAndTcpConcurrent"`
}

type GeneralSettings struct {
	Mode     string `yaml:"mode,omitempty" json:"mode"`
	AllowLAN *bool  `yaml:"allow_lan,omitempty" json:"allowLan"`
	IPv6     *bool  `yaml:"ipv6,omitempty" json:"ipv6"`
	LogLevel string `yaml:"log_level,omitempty" json:"logLevel"`
}

type PortSettings struct {
	HTTPPort  int `yaml:"http_port,omitempty" json:"httpPort"`
	SocksPort int `yaml:"socks_port,omitempty" json:"socksPort"`
	MixedPort int `yaml:"mixed_port,omitempty" json:"mixedPort"`
}

type DNSSettings struct {
	Override              bool              `yaml:"override" json:"override"`
	Listen                string            `yaml:"listen" json:"listen"`
	PreferH3              bool              `yaml:"prefer_h3" json:"preferH3"`
	UseHosts              bool              `yaml:"use_hosts" json:"useHosts"`
	UseSystemHosts        bool              `yaml:"use_system_hosts" json:"useSystemHosts"`
	RespectRules          bool              `yaml:"respect_rules" json:"respectRules"`
	IPv6                  bool              `yaml:"ipv6" json:"ipv6"`
	EnhancedMode          string            `yaml:"enhanced_mode" json:"enhancedMode"`
	FakeIPRange           string            `yaml:"fake_ip_range" json:"fakeIpRange"`
	FakeIPFilter          []string          `yaml:"fake_ip_filter" json:"fakeIpFilter"`
	DefaultNameserver     []string          `yaml:"default_nameserver" json:"defaultNameserver"`
	Nameserver            []string          `yaml:"nameserver" json:"nameserver"`
	Fallback              []string          `yaml:"fallback" json:"fallback"`
	ProxyServerNameserver []string          `yaml:"proxy_server_nameserver" json:"proxyServerNameserver"`
	NameserverPolicy      map[string]string `yaml:"nameserver_policy" json:"nameserverPolicy"`
	FallbackFilterGeoIP   bool              `yaml:"fallback_filter_geoip" json:"fallbackFilterGeoip"`
	FallbackFilterCode    string            `yaml:"fallback_filter_code" json:"fallbackFilterCode"`
	FallbackFilterIPCIDR  []string          `yaml:"fallback_filter_ipcidr" json:"fallbackFilterIpcidr"`
}

type TUNSettings struct {
	Managed             bool   `yaml:"managed" json:"managed"`
	Enable              bool   `yaml:"enable" json:"enable"`
	Stack               string `yaml:"stack" json:"stack"`
	AutoRoute           bool   `yaml:"auto_route" json:"autoRoute"`
	AutoRedirect        bool   `yaml:"auto_redirect" json:"autoRedirect"`
	AutoDetectInterface bool   `yaml:"auto_detect_interface" json:"autoDetectInterface"`
	StrictRoute         bool   `yaml:"strict_route" json:"strictRoute"`
	MTU                 int    `yaml:"mtu,omitempty" json:"mtu"`
}

type GeodataSettings struct {
	AutoUpdateCron string    `yaml:"auto_update_cron,omitempty" json:"autoUpdateCron"`
	LastUpdatedAt  time.Time `yaml:"last_updated_at,omitempty" json:"lastUpdatedAt,omitempty"`
}

type RemoteBackend struct {
	ID     string `yaml:"id" json:"id"`
	Name   string `yaml:"name" json:"name"`
	URL    string `yaml:"url" json:"url"`
	Secret string `yaml:"secret,omitempty" json:"secret,omitempty"`
}

type ProfileType string

const (
	ProfileTypeSubscription ProfileType = "subscription"
	ProfileTypeLocal        ProfileType = "local"
)

type ProxyStrategy string

const (
	ProxyStrategyAuto     ProxyStrategy = "auto"
	ProxyStrategyDirect   ProxyStrategy = "direct"
	ProxyStrategyLocal    ProxyStrategy = "local"
	ProxyStrategyExternal ProxyStrategy = "external"
)

type SubscriptionUserInfo struct {
	Upload   int64 `yaml:"upload" json:"upload"`
	Download int64 `yaml:"download" json:"download"`
	Total    int64 `yaml:"total" json:"total"`
	Expire   int64 `yaml:"expire" json:"expire"`
}

type Profile struct {
	ID            string                `yaml:"id" json:"id"`
	Name          string                `yaml:"name" json:"name"`
	Type          ProfileType           `yaml:"type" json:"type"`
	URL           string                `yaml:"url,omitempty" json:"url,omitempty"`
	Cron          string                `yaml:"cron,omitempty" json:"cron,omitempty"`
	UserAgent     string                `yaml:"user_agent,omitempty" json:"userAgent,omitempty"`
	ProxyStrategy ProxyStrategy         `yaml:"proxy_strategy,omitempty" json:"proxyStrategy,omitempty"`
	ExternalProxy string                `yaml:"external_proxy,omitempty" json:"externalProxy,omitempty"`
	UpdatedAt     time.Time             `yaml:"updated_at,omitempty" json:"updatedAt,omitempty"`
	LastStatus    string                `yaml:"last_status,omitempty" json:"lastStatus,omitempty"`
	LastError     string                `yaml:"last_error,omitempty" json:"lastError,omitempty"`
	SizeBytes     int64                 `yaml:"size_bytes,omitempty" json:"sizeBytes,omitempty"`
	UserInfo      *SubscriptionUserInfo `yaml:"user_info,omitempty" json:"userInfo,omitempty"`
}

type ProfilesState struct {
	ActiveID string    `yaml:"active_id" json:"activeId"`
	Items    []Profile `yaml:"items" json:"items"`
}

type CustomRule struct {
	ID      string `yaml:"id" json:"id"`
	Enabled bool   `yaml:"enabled" json:"enabled"`
	Type    string `yaml:"type" json:"type"`
	Payload string `yaml:"payload" json:"payload"`
	Target  string `yaml:"target" json:"target"`
	Comment string `yaml:"comment,omitempty" json:"comment,omitempty"`
}

type RuleSetBinding struct {
	ID        string `yaml:"id" json:"id"`
	Name      string `yaml:"name" json:"name"`
	Source    string `yaml:"source" json:"source"`
	Behavior  string `yaml:"behavior" json:"behavior"`
	Format    string `yaml:"format" json:"format"`
	URL       string `yaml:"url" json:"url"`
	Target    string `yaml:"target" json:"target"`
	NoResolve bool   `yaml:"no_resolve,omitempty" json:"noResolve,omitempty"`
	Interval  int    `yaml:"interval" json:"interval"`
	Enabled   bool   `yaml:"enabled" json:"enabled"`
	Comment   string `yaml:"comment,omitempty" json:"comment,omitempty"`
}

type Overrides struct {
	PrependRules   []CustomRule      `yaml:"prepend_rules" json:"prependRules"`
	RuleSets       []RuleSetBinding  `yaml:"rule_sets,omitempty" json:"ruleSets"`
	YAMLOverride   string            `yaml:"yaml_override" json:"yamlOverride"`
	ProxyPatches   map[string]string `yaml:"proxy_patches,omitempty" json:"proxyPatches,omitempty"`
	DeletedProxies []string          `yaml:"deleted_proxies,omitempty" json:"deletedProxies,omitempty"`
	GroupPatches   map[string]string `yaml:"group_patches,omitempty" json:"groupPatches,omitempty"`
	DeletedGroups  []string          `yaml:"deleted_groups,omitempty" json:"deletedGroups,omitempty"`
}

type SnapshotMeta struct {
	ID        string    `yaml:"id" json:"id"`
	Reason    string    `yaml:"reason" json:"reason"`
	CreatedAt time.Time `yaml:"created_at" json:"createdAt"`
	SizeBytes int64     `yaml:"size_bytes" json:"sizeBytes"`
}
