package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// LegacyEnv holds v2 environment variables for backward-compatible migration and runtime hints.
type LegacyEnv struct {
	SubURL                         string
	Secret                         string
	SubCron                        string
	DownloadProxy                  string
	AllowLAN                       string
	IPv6Enabled                    string
	Mode                           string
	TUNEnabled                     string
	TUNAutoRedirect                string
	DNSOverride                    string
	SubUserAgent                   string
	Authentication                 string
	HTTPPort                       string
	SocksPort                      string
	MixedPort                      string
	ForceUnifiedDelayAndTCPConcurr string
	SafePaths                      string
}

func ReadLegacyEnv() (LegacyEnv, error) {
	return ParseLegacyEnv(os.Getenv)
}

func ParseLegacyEnv(getenv func(string) string) (LegacyEnv, error) {
	env := LegacyEnv{
		SubURL:                         stripQuotes(getenv("SUB_URL")),
		Secret:                         stripQuotes(getenv("SECRET")),
		SubCron:                        stripQuotes(getenv("SUB_CRON")),
		DownloadProxy:                  stripQuotes(getenv("DOWNLOAD_PROXY")),
		AllowLAN:                       stripQuotes(getenv("ALLOW_LAN")),
		IPv6Enabled:                    stripQuotes(getenv("IPV6_ENABLED")),
		Mode:                           stripQuotes(getenv("MODE")),
		TUNEnabled:                     stripQuotes(getenv("TUN_ENABLED")),
		TUNAutoRedirect:                stripQuotes(getenv("TUN_AUTO_REDIRECT")),
		DNSOverride:                    stripQuotes(getenv("DNS_OVERRIDE")),
		SubUserAgent:                   stripQuotes(getenv("SUB_USER_AGENT")),
		Authentication:                 stripQuotes(getenv("AUTHENTICATION")),
		HTTPPort:                       stripQuotes(getenv("HTTP_PORT")),
		SocksPort:                      stripQuotes(getenv("SOCKS_PORT")),
		MixedPort:                      stripQuotes(getenv("MIXED_PORT")),
		ForceUnifiedDelayAndTCPConcurr: stripQuotes(getenv("FORCE_UNIFIED_DELAY_AND_TCP_CONCURRENT")),
		SafePaths:                      getenv("SAFE_PATHS"),
	}

	fields := map[string]string{
		"SUB_URL":                                env.SubURL,
		"SECRET":                                 env.Secret,
		"SUB_CRON":                               env.SubCron,
		"DOWNLOAD_PROXY":                         env.DownloadProxy,
		"ALLOW_LAN":                              env.AllowLAN,
		"IPV6_ENABLED":                           env.IPv6Enabled,
		"MODE":                                   env.Mode,
		"TUN_ENABLED":                            env.TUNEnabled,
		"TUN_AUTO_REDIRECT":                      env.TUNAutoRedirect,
		"DNS_OVERRIDE":                           env.DNSOverride,
		"SUB_USER_AGENT":                         env.SubUserAgent,
		"AUTHENTICATION":                         env.Authentication,
		"HTTP_PORT":                              env.HTTPPort,
		"SOCKS_PORT":                             env.SocksPort,
		"MIXED_PORT":                             env.MixedPort,
		"FORCE_UNIFIED_DELAY_AND_TCP_CONCURRENT": env.ForceUnifiedDelayAndTCPConcurr,
	}
	for name, val := range fields {
		if strings.ContainsAny(val, "\r\n") {
			return env, fmt.Errorf("%s 不允许包含换行符", name)
		}
	}

	if env.Mode != "" && env.Mode != "rule" && env.Mode != "global" && env.Mode != "direct" {
		return env, fmt.Errorf("MODE 仅支持 rule、global 或 direct")
	}
	for name, val := range map[string]string{
		"ALLOW_LAN":                              env.AllowLAN,
		"IPV6_ENABLED":                           env.IPv6Enabled,
		"TUN_ENABLED":                            env.TUNEnabled,
		"TUN_AUTO_REDIRECT":                      env.TUNAutoRedirect,
		"DNS_OVERRIDE":                           env.DNSOverride,
		"FORCE_UNIFIED_DELAY_AND_TCP_CONCURRENT": env.ForceUnifiedDelayAndTCPConcurr,
	} {
		if val != "" && val != "true" && val != "false" {
			return env, fmt.Errorf("%s 仅支持 true 或 false", name)
		}
	}
	for name, val := range map[string]string{
		"HTTP_PORT":  env.HTTPPort,
		"SOCKS_PORT": env.SocksPort,
		"MIXED_PORT": env.MixedPort,
	} {
		if _, err := parseOptionalPort(name, val); err != nil {
			return env, err
		}
	}
	return env, nil
}

func (e LegacyEnv) HasAnyOverrides() bool {
	return e.SubURL != "" || e.Secret != "" || e.AllowLAN != "" || e.IPv6Enabled != "" ||
		e.Mode != "" || e.TUNEnabled != "" || e.DNSOverride != "" || e.Authentication != "" ||
		e.HTTPPort != "" || e.SocksPort != "" || e.MixedPort != "" ||
		e.ForceUnifiedDelayAndTCPConcurr == "true"
}

// ApplyToSettings maps v2 env values onto Settings for seamless v2 -> v3 migration.
func (e LegacyEnv) ApplyToSettings(s *Settings) error {
	if e.Secret != "" {
		s.Secret = e.Secret
	}
	if e.Mode != "" {
		s.General.Mode = e.Mode
	}
	if e.AllowLAN != "" {
		s.General.AllowLAN = BoolPtr(e.AllowLAN == "true")
	}
	if e.IPv6Enabled != "" {
		s.General.IPv6 = BoolPtr(e.IPv6Enabled == "true")
	}
	if p, err := parseOptionalPort("HTTP_PORT", e.HTTPPort); err != nil {
		return err
	} else if p > 0 {
		s.Ports.HTTPPort = p
	}
	if p, err := parseOptionalPort("SOCKS_PORT", e.SocksPort); err != nil {
		return err
	} else if p > 0 {
		s.Ports.SocksPort = p
	}
	if p, err := parseOptionalPort("MIXED_PORT", e.MixedPort); err != nil {
		return err
	} else if p > 0 {
		s.Ports.MixedPort = p
	}
	if e.Authentication != "" {
		entries, err := ParseAuthenticationCSV(e.Authentication)
		if err != nil {
			return err
		}
		s.Authentication = entries
	}
	if e.DNSOverride != "" {
		s.DNS.Override = e.DNSOverride == "true"
	}
	if e.TUNEnabled != "" {
		s.TUN.Managed = true
		s.TUN.Enable = e.TUNEnabled == "true"
		if e.TUNAutoRedirect != "" {
			s.TUN.AutoRedirect = e.TUNAutoRedirect == "true"
		} else {
			s.TUN.AutoRedirect = true
		}
	}
	if e.ForceUnifiedDelayAndTCPConcurr == "true" {
		s.ForceUnifiedDelayAndTCPConcurr = true
	}
	s.LegacyEnvImported = true
	return nil
}

func (e LegacyEnv) BuildInitialProfile() *Profile {
	if e.SubURL == "" {
		return nil
	}
	ua := e.SubUserAgent
	if ua == "" {
		ua = "clash.meta"
	}
	strategy := ProxyStrategyAuto
	return &Profile{
		ID:            "default-sub",
		Name:          "默认订阅",
		Type:          ProfileTypeSubscription,
		URL:           e.SubURL,
		Cron:          e.SubCron,
		UserAgent:     ua,
		ProxyStrategy: strategy,
		ExternalProxy: e.DownloadProxy,
	}
}

func ParseAuthenticationCSV(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		colon := strings.IndexByte(item, ':')
		if item == "" || colon <= 0 || colon == len(item)-1 {
			return nil, fmt.Errorf("AUTHENTICATION 必须使用 username:password 格式")
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("AUTHENTICATION 未包含有效凭据")
	}
	return out, nil
}

func parseOptionalPort(name, val string) (int, error) {
	if val == "" {
		return 0, nil
	}
	p, err := strconv.Atoi(val)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("%s 必须是 1 到 65535 之间的整数", name)
	}
	return p, nil
}

func stripQuotes(v string) string {
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}
