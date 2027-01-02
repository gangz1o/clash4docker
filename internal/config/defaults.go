package config

import "github.com/gangz1o/clash4docker/internal/memguard"

func BoolPtr(v bool) *bool {
	return &v
}

// GatewayEssentialFakeIPFilters are local and router-management hostnames that must never
// resolve to Fake-IP on gateway deployments (e.g. Asuswrt-Merlin / OpenWrt).
var GatewayEssentialFakeIPFilters = []string{
	"*.lan",
	"*.local",
	"*.localhost",
	"*.localdomain",
	"router.asus.com",
	"www.asusrouter.com",
	"asusrouter.com",
	"*.asusrouter.com",
}

func DefaultDNSSettings() DNSSettings {
	fakeIPFilter := make([]string, 0, len(GatewayEssentialFakeIPFilters)+28)
	fakeIPFilter = append(fakeIPFilter, GatewayEssentialFakeIPFilters...)
	fakeIPFilter = append(fakeIPFilter,
		"*.home.arpa",
		"+.home.arpa",
		"geosite:private",
		"localhost.ptlogin2.qq.com",
		// NTP time sync
		"time.*.com",
		"time.*.gov",
		"time.*.edu.cn",
		"time.*.apple.com",
		"ntp.*.com",
		"+.ntp.org",
		"+.pool.ntp.org",
		"time1.cloud.tencent.com",
		// STUN / WebRTC
		"+.stun.*.*",
		"+.stun.*.*.*",
		"+.stun.*.*.*.*",
		// Captive Portal & connectivity checks (Windows / Apple / Android / Firefox)
		"dns.msftncsi.com",
		"www.msftncsi.com",
		"www.msftconnecttest.com",
		"+.msftconnecttest.com",
		"+.msftncsi.com",
		"captive.apple.com",
		"connectivitycheck.gstatic.com",
		"connectivitycheck.android.com",
		"clients3.google.com",
		"detectportal.firefox.com",
		// Tailscale & NAS QuickConnect
		"+.tailscale.com",
		"*.quickconnect.to",
		"+.quickconnect.cn",
		"*.synology.com",
	)
	return DNSSettings{
		Override:       false,
		Listen:         ":1053",
		PreferH3:       !memguard.IsTightMemory() && !memguard.IsMobile(),
		UseHosts:       true,
		UseSystemHosts: true,
		RespectRules:   false,
		IPv6:           true,
		EnhancedMode:   "fake-ip",
		FakeIPRange:    "198.18.0.1/16",
		FakeIPFilter:   fakeIPFilter,
		DefaultNameserver: []string{"223.5.5.5", "119.29.29.29"},
		Nameserver: []string{
			"https://doh.pub/dns-query",
			"https://dns.alidns.com/dns-query",
		},
		Fallback: []string{
			"tls://8.8.4.4",
			"tls://1.1.1.1",
		},
		ProxyServerNameserver: []string{
			"https://doh.pub/dns-query",
			"https://dns.alidns.com/dns-query",
		},
		NameserverPolicy: map[string]string{
			"geosite:cn": "https://doh.pub/dns-query",
		},
		FallbackFilterGeoIP:  true,
		FallbackFilterCode:   "CN",
		FallbackFilterIPCIDR: []string{"240.0.0.0/4"},
	}
}

func DefaultTUNSettings() TUNSettings {
	return TUNSettings{
		Managed:             false,
		Enable:              false,
		Stack:               "mixed",
		AutoRoute:           true,
		AutoRedirect:        true,
		AutoDetectInterface: true,
		StrictRoute:         false,
		MTU:                 0,
		RouteExcludeAddress: []string{},
		ExcludeInterface:    []string{},
	}
}

func DefaultSnifferSettings() SnifferSettings {
	return SnifferSettings{
		Override:            false,
		Enable:              true,
		ForceDNSMapping:     true,
		ParsePureIP:         true,
		OverrideDestination: true,
		SniffHTTP:           true,
		SniffTLS:            true,
		SniffQUIC:           true,
		SkipDomain: []string{
			"Mijia Cloud",
			"+.push.apple.com",
		},
	}
}

func DefaultSmartSettings() SmartSettings {
	return SmartSettings{
		Override:    false,
		UseLightGBM: true,
		CollectData: true,
		Strategy:    "sticky-sessions",
	}
}

func DefaultAutoUpdateSettings() AutoUpdateSettings {
	return AutoUpdateSettings{
		AutoUpdateApp:  false,
		AutoUpdateCore: false,
		Cron:           "0 4 * * *",
	}
}

func DefaultNotifySettings() NotifySettings {
	return NotifySettings{
		Enabled:  false,
		Channels: []NotifyChannel{},
		Events: NotifyEventConfig{
			CoreCrash:      true,
			SubFail:        true,
			AutoSwitch:     false,
			WebDAVFail:     true,
			SubExpireDays:  3,
			TrafficPercent: 85,
		},
	}
}

func DefaultMCPSettings() MCPSettings {
	return MCPSettings{
		Enabled:       false,
		Token:         "",
		AccessMode:    MCPAccessStandard,
		ExposePlugins: true,
	}
}

func DefaultSettings() Settings {
	return Settings{
		Initialized: false,
		General: GeneralSettings{
			Mode:                         "",
			AllowLAN:                     nil,
			IPv6:                         nil,
			LogLevel:                     "",
			CloseConnectionsOnModeSwitch: BoolPtr(true),
		},
		Ports:          PortSettings{},
		Authentication: []string{},
		DNS:            DefaultDNSSettings(),
		TUN:            DefaultTUNSettings(),
		Sniffer:        DefaultSnifferSettings(),
		Smart:          DefaultSmartSettings(),
		Geodata:        GeodataSettings{},
		AutoUpdate:     DefaultAutoUpdateSettings(),
		Notify:         DefaultNotifySettings(),
		MCP:            DefaultMCPSettings(),
		RemoteBackends: []RemoteBackend{},
	}
}

func DefaultOverrides() Overrides {
	return Overrides{
		PrependRules:        []CustomRule{},
		RuleSets:            []RuleSetBinding{},
		YAMLOverride:        "",
		ScriptEnabled:       false,
		Script:              "",
		ProxyPatches:        map[string]string{},
		DeletedProxies:      []string{},
		GroupPatches:        map[string]string{},
		DeletedGroups:       []string{},
		GroupMemberAdds:     map[string][]string{},
		GroupMemberRemovals: map[string][]string{},
		Chains:              []ProxyChain{},
	}
}
