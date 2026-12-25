package config

func BoolPtr(v bool) *bool {
	return &v
}

func DefaultDNSSettings() DNSSettings {
	return DNSSettings{
		Override:       false,
		Listen:         "0.0.0.0:1053",
		PreferH3:       true,
		UseHosts:       true,
		UseSystemHosts: true,
		RespectRules:   false,
		IPv6:           true,
		EnhancedMode:   "fake-ip",
		FakeIPRange:    "198.18.0.1/16",
		FakeIPFilter: []string{
			"*.lan",
			"*.local",
			"*.localhost",
			"localhost.ptlogin2.qq.com",
		},
		DefaultNameserver: []string{"223.5.5.5"},
		Nameserver: []string{
			"https://doh.pub/dns-query",
			"https://dns.alidns.com/dns-query",
			"system://",
		},
		Fallback: []string{
			"tls://8.8.4.4",
			"tls://1.1.1.1",
		},
		ProxyServerNameserver: []string{
			"https://doh.pub/dns-query",
		},
		NameserverPolicy: map[string]string{
			"geosite:cn":  "https://doh.pub/dns-query",
			"geosite:gfw": "tls://1.1.1.1",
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
	}
}

func DefaultSettings() Settings {
	return Settings{
		Initialized: false,
		General: GeneralSettings{
			Mode:     "",
			AllowLAN: nil,
			IPv6:     nil,
			LogLevel: "",
		},
		Ports:          PortSettings{},
		Authentication: []string{},
		DNS:            DefaultDNSSettings(),
		TUN:            DefaultTUNSettings(),
		Geodata:        GeodataSettings{},
		RemoteBackends: []RemoteBackend{},
	}
}

func DefaultOverrides() Overrides {
	return Overrides{
		PrependRules:   []CustomRule{},
		RuleSets:       []RuleSetBinding{},
		YAMLOverride:   "",
		ProxyPatches:   map[string]string{},
		DeletedProxies: []string{},
		GroupPatches:   map[string]string{},
		DeletedGroups:  []string{},
	}
}
