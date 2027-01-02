package config

import (
	"encoding/json"
	"time"
)

type AppMode string

const (
	AppModeSetup    AppMode = "setup"
	AppModeManaged  AppMode = "managed"
	AppModeReadOnly AppMode = "readonly"
)

type Settings struct {
	Initialized                    bool               `yaml:"initialized" json:"initialized"`
	Secret                         string             `yaml:"secret" json:"secret"`
	General                        GeneralSettings    `yaml:"general" json:"general"`
	Ports                          PortSettings       `yaml:"ports" json:"ports"`
	Authentication                 []string           `yaml:"authentication" json:"authentication"`
	DNS                            DNSSettings        `yaml:"dns" json:"dns"`
	TUN                            TUNSettings        `yaml:"tun" json:"tun"`
	Sniffer                        SnifferSettings    `yaml:"sniffer" json:"sniffer"`
	Smart                          SmartSettings      `yaml:"smart" json:"smart"`
	Geodata                        GeodataSettings    `yaml:"geodata" json:"geodata"`
	AutoUpdate                     AutoUpdateSettings `yaml:"auto_update" json:"autoUpdate"`
	Notify                         NotifySettings     `yaml:"notify" json:"notify"`
	MCP                            MCPSettings        `yaml:"mcp" json:"mcp"`
	RemoteBackends                 []RemoteBackend    `yaml:"remote_backends" json:"remoteBackends"`
	LegacyEnvImported              bool               `yaml:"legacy_env_imported" json:"legacyEnvImported"`
	ForceUnifiedDelayAndTCPConcurr bool               `yaml:"force_unified_delay_and_tcp_concurrent" json:"forceUnifiedDelayAndTcpConcurrent"`
}

type MCPAccessMode string

const (
	MCPAccessReadOnly MCPAccessMode = "readonly"
	MCPAccessStandard MCPAccessMode = "standard"
	MCPAccessFull     MCPAccessMode = "full"
)

type MCPSettings struct {
	Enabled       bool          `yaml:"enabled" json:"enabled"`
	Token         string        `yaml:"token,omitempty" json:"token"`
	AccessMode    MCPAccessMode `yaml:"access_mode,omitempty" json:"accessMode"`
	ExposePlugins bool          `yaml:"expose_plugins" json:"exposePlugins"`
}

type GeneralSettings struct {
	Mode                         string `yaml:"mode,omitempty" json:"mode"`
	AllowLAN                     *bool  `yaml:"allow_lan,omitempty" json:"allowLan"`
	IPv6                         *bool  `yaml:"ipv6,omitempty" json:"ipv6"`
	LogLevel                     string `yaml:"log_level,omitempty" json:"logLevel"`
	CloseConnectionsOnModeSwitch *bool  `yaml:"close_connections_on_mode_switch,omitempty" json:"closeConnectionsOnModeSwitch"`
}

// ShouldCloseConnectionsOnModeSwitch reports whether switching proxy mode should close
// existing connections so keep-alive sessions immediately adopt the new routing mode.
// Defaults to true when unset.
func (g GeneralSettings) ShouldCloseConnectionsOnModeSwitch() bool {
	if g.CloseConnectionsOnModeSwitch == nil {
		return true
	}
	return *g.CloseConnectionsOnModeSwitch
}

type PortSettings struct {
	HTTPPort   int `yaml:"http_port,omitempty" json:"httpPort"`
	SocksPort  int `yaml:"socks_port,omitempty" json:"socksPort"`
	MixedPort  int `yaml:"mixed_port,omitempty" json:"mixedPort"`
	RedirPort  int `yaml:"redir_port,omitempty" json:"redirPort,omitempty"`
	TProxyPort int `yaml:"tproxy_port,omitempty" json:"tproxyPort,omitempty"`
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
	Managed             bool     `yaml:"managed" json:"managed"`
	Enable              bool     `yaml:"enable" json:"enable"`
	Stack               string   `yaml:"stack" json:"stack"`
	Device              string   `yaml:"device,omitempty" json:"device,omitempty"`
	AutoRoute           bool     `yaml:"auto_route" json:"autoRoute"`
	AutoRedirect        bool     `yaml:"auto_redirect" json:"autoRedirect"`
	AutoDetectInterface bool     `yaml:"auto_detect_interface" json:"autoDetectInterface"`
	StrictRoute         bool     `yaml:"strict_route" json:"strictRoute"`
	MTU                 int      `yaml:"mtu,omitempty" json:"mtu"`
	RouteExcludeAddress []string `yaml:"route_exclude_address,omitempty" json:"routeExcludeAddress,omitempty"`
	ExcludeInterface    []string `yaml:"exclude_interface,omitempty" json:"excludeInterface,omitempty"`
}

type SnifferSettings struct {
	Override            bool     `yaml:"override" json:"override"`
	Enable              bool     `yaml:"enable" json:"enable"`
	ForceDNSMapping     bool     `yaml:"force_dns_mapping" json:"forceDnsMapping"`
	ParsePureIP         bool     `yaml:"parse_pure_ip" json:"parsePureIp"`
	OverrideDestination bool     `yaml:"override_destination" json:"overrideDestination"`
	SniffHTTP           bool     `yaml:"sniff_http" json:"sniffHttp"`
	SniffTLS            bool     `yaml:"sniff_tls" json:"sniffTls"`
	SniffQUIC           bool     `yaml:"sniff_quic" json:"sniffQuic"`
	SkipDomain          []string `yaml:"skip_domain,omitempty" json:"skipDomain"`
}

func (s SnifferSettings) MarshalJSON() ([]byte, error) {
	type alias SnifferSettings
	out := alias(s)
	if out.SkipDomain == nil {
		out.SkipDomain = []string{}
	}
	return json.Marshal(out)
}

type SmartSettings struct {
	Override    bool   `yaml:"override" json:"override"`
	UseLightGBM bool   `yaml:"use_lightgbm" json:"useLightgbm"`
	CollectData bool   `yaml:"collect_data" json:"collectData"`
	Strategy    string `yaml:"strategy,omitempty" json:"strategy,omitempty"` // sticky-sessions | round-robin
}

type GeodataSettings struct {
	AutoUpdateCron string    `yaml:"auto_update_cron,omitempty" json:"autoUpdateCron"`
	LastUpdatedAt  time.Time `yaml:"last_updated_at,omitempty" json:"lastUpdatedAt,omitzero"`
	GithubMirror   string    `yaml:"github_mirror,omitempty" json:"githubMirror,omitempty"`
}

type AutoUpdateSettings struct {
	AutoUpdateApp   bool   `yaml:"auto_update_app" json:"autoUpdateApp"`
	AutoUpdateCore  bool   `yaml:"auto_update_core" json:"autoUpdateCore"`
	Cron            string `yaml:"cron,omitempty" json:"cron"`
	WatchtowerURL   string `yaml:"watchtower_url,omitempty" json:"watchtowerUrl,omitempty"`
	WatchtowerToken string `yaml:"watchtower_token,omitempty" json:"watchtowerToken,omitempty"`
}

type NotifyChannel struct {
	ID      string `yaml:"id" json:"id"`
	Name    string `yaml:"name" json:"name"`
	Type    string `yaml:"type" json:"type"` // webhook | telegram | bark | wecom | feishu
	Enabled bool   `yaml:"enabled" json:"enabled"`
	URL     string `yaml:"url,omitempty" json:"url,omitempty"`
	Token   string `yaml:"token,omitempty" json:"token,omitempty"`
	ChatID  string `yaml:"chat_id,omitempty" json:"chatId,omitempty"`
	Secret  string `yaml:"secret,omitempty" json:"secret,omitempty"`
}

type NotifyEventConfig struct {
	CoreCrash      bool `yaml:"core_crash" json:"coreCrash"`
	SubFail        bool `yaml:"sub_fail" json:"subFail"`
	AutoSwitch     bool `yaml:"auto_switch" json:"autoSwitch"`
	WebDAVFail     bool `yaml:"webdav_fail" json:"webdavFail"`
	SubExpireDays  int  `yaml:"sub_expire_days" json:"subExpireDays"`
	TrafficPercent int  `yaml:"traffic_percent" json:"trafficPercent"`
}

type NotifySettings struct {
	Enabled  bool              `yaml:"enabled" json:"enabled"`
	Channels []NotifyChannel   `yaml:"channels" json:"channels"`
	Events   NotifyEventConfig `yaml:"events" json:"events"`
}

type RemoteBackend struct {
	ID     string `yaml:"id" json:"id"`
	Name   string `yaml:"name" json:"name"`
	URL    string `yaml:"url" json:"url"`
	Secret string `yaml:"secret,omitempty" json:"secret,omitempty"`
}

type DeviceAlias struct {
	IP     string `yaml:"ip" json:"ip"`
	Name   string `yaml:"name" json:"name"`
	Note   string `yaml:"note,omitempty" json:"note,omitempty"`
	Target string `yaml:"target,omitempty" json:"target,omitempty"` // optional quick-bound target group
}

type ProfileType string

const (
	ProfileTypeSubscription ProfileType = "subscription"
	ProfileTypeLocal        ProfileType = "local"
	ProfileTypeComposite    ProfileType = "composite"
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
	ID             string                `yaml:"id" json:"id"`
	Name           string                `yaml:"name" json:"name"`
	Type           ProfileType           `yaml:"type" json:"type"`
	URL            string                `yaml:"url,omitempty" json:"url,omitempty"`
	Cron           string                `yaml:"cron,omitempty" json:"cron,omitempty"`
	UserAgent      string                `yaml:"user_agent,omitempty" json:"userAgent,omitempty"`
	ProxyStrategy  ProxyStrategy         `yaml:"proxy_strategy,omitempty" json:"proxyStrategy,omitempty"`
	ExternalProxy  string                `yaml:"external_proxy,omitempty" json:"externalProxy,omitempty"`
	SourceIDs      []string              `yaml:"source_ids,omitempty" json:"sourceIds,omitempty"`
	SourceFormat   string                `yaml:"source_format,omitempty" json:"sourceFormat,omitempty"` // "" | "yaml" | "nodes"
	NodeCount      int                   `yaml:"node_count,omitempty" json:"nodeCount,omitempty"`
	OverrideMode   string                `yaml:"override_mode,omitempty" json:"overrideMode,omitempty"` // global (default) | isolated | merged
	WebPageURL     string                `yaml:"web_page_url,omitempty" json:"webPageUrl,omitempty"`
	UpdateInterval int                   `yaml:"update_interval,omitempty" json:"updateInterval,omitempty"` // hours from Profile-Update-Interval
	UpdatedAt      time.Time             `yaml:"updated_at,omitempty" json:"updatedAt,omitzero"`
	LastStatus     string                `yaml:"last_status,omitempty" json:"lastStatus,omitempty"`
	LastError      string                `yaml:"last_error,omitempty" json:"lastError,omitempty"`
	SizeBytes      int64                 `yaml:"size_bytes,omitempty" json:"sizeBytes,omitempty"`
	UserInfo       *SubscriptionUserInfo `yaml:"user_info,omitempty" json:"userInfo,omitempty"`
}

type ProfilesState struct {
	ActiveID string    `yaml:"active_id" json:"activeId"`
	Items    []Profile `yaml:"items" json:"items"`
}

type CustomRule struct {
	ID        string `yaml:"id" json:"id"`
	Enabled   bool   `yaml:"enabled" json:"enabled"`
	Type      string `yaml:"type" json:"type"`
	Payload   string `yaml:"payload" json:"payload"`
	Target    string `yaml:"target" json:"target"`
	NoResolve bool   `yaml:"no_resolve,omitempty" json:"noResolve,omitempty"`
	Comment   string `yaml:"comment,omitempty" json:"comment,omitempty"`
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
	PrependRules        []CustomRule        `yaml:"prepend_rules" json:"prependRules"`
	RuleSets            []RuleSetBinding    `yaml:"rule_sets,omitempty" json:"ruleSets"`
	YAMLOverride        string              `yaml:"yaml_override" json:"yamlOverride"`
	ExtraYAMLOverrides  []string            `yaml:"-" json:"-"`
	ScriptEnabled       bool                `yaml:"script_enabled,omitempty" json:"scriptEnabled"`
	Script              string              `yaml:"script,omitempty" json:"script"`
	ExtraScripts        []string            `yaml:"-" json:"-"`
	ProxyPatches        map[string]string   `yaml:"proxy_patches,omitempty" json:"proxyPatches,omitempty"`
	DeletedProxies      []string            `yaml:"deleted_proxies,omitempty" json:"deletedProxies,omitempty"`
	GroupPatches        map[string]string   `yaml:"group_patches,omitempty" json:"groupPatches,omitempty"`
	DeletedGroups       []string            `yaml:"deleted_groups,omitempty" json:"deletedGroups,omitempty"`
	GroupMemberAdds     map[string][]string `yaml:"group_member_adds,omitempty" json:"groupMemberAdds,omitempty"`
	GroupMemberRemovals map[string][]string `yaml:"group_member_removals,omitempty" json:"groupMemberRemovals,omitempty"`
	Chains              []ProxyChain        `yaml:"chains,omitempty" json:"chains,omitempty"`
}

type SnapshotMeta struct {
	ID        string    `yaml:"id" json:"id"`
	Reason    string    `yaml:"reason" json:"reason"`
	CreatedAt time.Time `yaml:"created_at" json:"createdAt"`
	SizeBytes int64     `yaml:"size_bytes" json:"sizeBytes"`
}

// SnapshotState captures control-plane state alongside a compiled config snapshot
// so rollback can restore consistent settings/overrides without being overwritten on the next compile.
type SnapshotState struct {
	ActiveID         string               `yaml:"active_id,omitempty"`
	Settings         *Settings            `yaml:"settings,omitempty"`
	Overrides        *Overrides           `yaml:"overrides,omitempty"`
	ProfileOverrides map[string]Overrides `yaml:"profile_overrides,omitempty"`
	Home             *HomeGatewayConfig   `yaml:"home,omitempty"`
}
