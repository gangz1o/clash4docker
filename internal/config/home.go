package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type HomeProtocol string

const (
	HomeProtocolSnell       HomeProtocol = "snell"
	HomeProtocolShadowsocks HomeProtocol = "shadowsocks"
	HomeProtocolVLESS       HomeProtocol = "vless"
	HomeProtocolHysteria2   HomeProtocol = "hysteria2"
)

type HomeRouteMode string

const (
	HomeRouteLANOnly     HomeRouteMode = "lan_only"
	HomeRouteHomeDirect  HomeRouteMode = "home_direct"
	HomeRouteFullRules   HomeRouteMode = "full_rules"
	HomeRouteCustomGroup HomeRouteMode = "custom_group"
)

var DefaultHomeLANSubnets = []string{
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"100.64.0.0/10",
	"fc00::/7",
}

const (
	DefaultRealityDest = "www.apple.com:443"
	DefaultRealitySNI  = "www.apple.com"
	DefaultHy2SNI      = "home.glash.local"
	DefaultSSCipher    = "aes-256-gcm"
	DefaultVLESSFlow   = "xtls-rprx-vision"
)

type HomeEndpoint struct {
	ID          string        `yaml:"id" json:"id"`
	Name        string        `yaml:"name" json:"name"`
	Enabled     bool          `yaml:"enabled" json:"enabled"`
	Protocol    HomeProtocol  `yaml:"protocol" json:"protocol"`
	Listen      string        `yaml:"listen,omitempty" json:"listen,omitempty"` // default "0.0.0.0"; "::" for dual-stack; "127.0.0.1" for relay-only
	Port        int           `yaml:"port" json:"port"`
	RouteMode   HomeRouteMode `yaml:"route_mode" json:"routeMode"`
	TargetGroup string        `yaml:"target_group,omitempty" json:"targetGroup,omitempty"`
	AllowedLANs []string      `yaml:"allowed_lans,omitempty" json:"allowedLans"`
	UDP         bool          `yaml:"udp" json:"udp"`

	// Snell fields
	PSK          string `yaml:"psk,omitempty" json:"psk,omitempty"`
	SnellVersion int    `yaml:"snell_version,omitempty" json:"snellVersion,omitempty"` // 3 | 4 | 5 | 6 (default 4)

	// Shadowsocks fields
	Cipher   string `yaml:"cipher,omitempty" json:"cipher,omitempty"`
	Password string `yaml:"password,omitempty" json:"password,omitempty"`

	// VLESS-Reality fields
	UUID           string `yaml:"uuid,omitempty" json:"uuid,omitempty"`
	Flow           string `yaml:"flow,omitempty" json:"flow,omitempty"`
	RealityDest    string `yaml:"reality_dest,omitempty" json:"realityDest,omitempty"`
	RealitySNI     string `yaml:"reality_sni,omitempty" json:"realitySni,omitempty"`
	RealityPrivKey string `yaml:"reality_private_key,omitempty" json:"realityPrivateKey,omitempty"`
	RealityPubKey  string `yaml:"reality_public_key,omitempty" json:"realityPublicKey,omitempty"`
	RealityShortID string `yaml:"reality_short_id,omitempty" json:"realityShortId,omitempty"`

	// Hysteria2 fields
	Hy2Password   string `yaml:"hy2_password,omitempty" json:"hy2Password,omitempty"`
	Hy2SNI        string `yaml:"hy2_sni,omitempty" json:"hy2Sni,omitempty"`
	Hy2Obfs       string `yaml:"hy2_obfs,omitempty" json:"hy2Obfs,omitempty"` // "" | "salamander"
	Hy2ObfsPass   string `yaml:"hy2_obfs_password,omitempty" json:"hy2ObfsPassword,omitempty"`
	Hy2UpMbps     int    `yaml:"hy2_up_mbps,omitempty" json:"hy2UpMbps,omitempty"`
	Hy2DownMbps   int    `yaml:"hy2_down_mbps,omitempty" json:"hy2DownMbps,omitempty"`
	Hy2CertPEM    string `yaml:"hy2_cert_pem,omitempty" json:"-"`
	Hy2KeyPEM     string `yaml:"hy2_key_pem,omitempty" json:"-"`
	Hy2CertSHA256 string `yaml:"hy2_cert_sha256,omitempty" json:"hy2CertSha256,omitempty"`
}

type HomeTailscaleConfig struct {
	CoexistGuard    bool     `yaml:"coexist_guard" json:"coexistGuard"`
	DirectRules     bool     `yaml:"direct_rules" json:"directRules"`
	SocketPath      string   `yaml:"socket_path,omitempty" json:"socketPath,omitempty"`
	ControlURL      string   `yaml:"control_url,omitempty" json:"controlUrl,omitempty"`
	AdvertiseRoutes []string `yaml:"advertise_routes,omitempty" json:"advertiseRoutes"`
}

type HomeRelayMapping struct {
	EndpointID string `yaml:"endpoint_id" json:"endpointId"`
	RemotePort int    `yaml:"remote_port" json:"remotePort"`
}

type HomeRelayConfig struct {
	Enabled            bool               `yaml:"enabled" json:"enabled"`
	ServerAddr         string             `yaml:"server_addr,omitempty" json:"serverAddr,omitempty"`
	PublicHost         string             `yaml:"public_host,omitempty" json:"publicHost,omitempty"`
	Token              string             `yaml:"token,omitempty" json:"token,omitempty"`
	CertFingerprint    string             `yaml:"cert_fingerprint,omitempty" json:"certFingerprint,omitempty"`
	ServerName         string             `yaml:"server_name,omitempty" json:"serverName,omitempty"`
	InsecureSkipVerify bool               `yaml:"insecure_skip_verify,omitempty" json:"insecureSkipVerify,omitempty"`
	Mappings           []HomeRelayMapping `yaml:"mappings,omitempty" json:"mappings"`
}

type HomeGatewayConfig struct {
	PublicHost     string              `yaml:"public_host,omitempty" json:"publicHost,omitempty"`
	PublicIPv6Host string              `yaml:"public_ipv6_host,omitempty" json:"publicIpv6Host,omitempty"`
	Endpoints      []HomeEndpoint      `yaml:"endpoints" json:"endpoints"`
	Tailscale      HomeTailscaleConfig `yaml:"tailscale" json:"tailscale"`
	Relay          HomeRelayConfig     `yaml:"relay" json:"relay"`
}

func (ep HomeEndpoint) MarshalJSON() ([]byte, error) {
	type alias HomeEndpoint
	out := alias(ep)
	if out.AllowedLANs == nil {
		out.AllowedLANs = []string{}
	}
	return json.Marshal(out)
}

func (ts HomeTailscaleConfig) MarshalJSON() ([]byte, error) {
	type alias HomeTailscaleConfig
	out := alias(ts)
	if out.AdvertiseRoutes == nil {
		out.AdvertiseRoutes = []string{}
	}
	return json.Marshal(out)
}

func (r HomeRelayConfig) MarshalJSON() ([]byte, error) {
	type alias HomeRelayConfig
	out := alias(r)
	if out.Mappings == nil {
		out.Mappings = []HomeRelayMapping{}
	}
	return json.Marshal(out)
}

func (c HomeGatewayConfig) MarshalJSON() ([]byte, error) {
	type alias HomeGatewayConfig
	out := alias(c)
	if out.Endpoints == nil {
		out.Endpoints = []HomeEndpoint{}
	}
	return json.Marshal(out)
}

func DefaultHomeGatewayConfig() HomeGatewayConfig {
	return HomeGatewayConfig{
		Endpoints: []HomeEndpoint{},
		Tailscale: HomeTailscaleConfig{
			CoexistGuard:    false,
			DirectRules:     true,
			AdvertiseRoutes: []string{},
		},
		Relay: HomeRelayConfig{
			Enabled:  false,
			Mappings: []HomeRelayMapping{},
		},
	}
}

func CloneHomeGatewayConfig(src HomeGatewayConfig) HomeGatewayConfig {
	out := src
	out.Endpoints = make([]HomeEndpoint, len(src.Endpoints))
	for i, ep := range src.Endpoints {
		cp := ep
		if ep.AllowedLANs != nil {
			cp.AllowedLANs = append([]string{}, ep.AllowedLANs...)
		} else {
			cp.AllowedLANs = []string{}
		}
		out.Endpoints[i] = cp
	}
	if src.Tailscale.AdvertiseRoutes != nil {
		out.Tailscale.AdvertiseRoutes = append([]string{}, src.Tailscale.AdvertiseRoutes...)
	} else {
		out.Tailscale.AdvertiseRoutes = []string{}
	}
	if src.Relay.Mappings != nil {
		out.Relay.Mappings = append([]HomeRelayMapping{}, src.Relay.Mappings...)
	} else {
		out.Relay.Mappings = []HomeRelayMapping{}
	}
	return out
}

func (c HomeGatewayConfig) HasAnyEnabledEndpoint() bool {
	for _, ep := range c.Endpoints {
		if ep.Enabled {
			return true
		}
	}
	return false
}

func (c HomeGatewayConfig) FindEndpoint(id string) (HomeEndpoint, bool) {
	for _, ep := range c.Endpoints {
		if ep.ID == id {
			return ep, true
		}
	}
	return HomeEndpoint{}, false
}

// EffectiveAllowedLANs returns validated LAN CIDRs, falling back to DefaultHomeLANSubnets when empty.
func (ep HomeEndpoint) EffectiveAllowedLANs() []string {
	if len(ep.AllowedLANs) > 0 {
		return ep.AllowedLANs
	}
	return append([]string{}, DefaultHomeLANSubnets...)
}

// EffectiveListen returns the bind IP for the Mihomo listener (defaults safely to 0.0.0.0).
func (ep HomeEndpoint) EffectiveListen() string {
	l := strings.TrimSpace(ep.Listen)
	if l == "" {
		return "0.0.0.0"
	}
	return l
}

// RelayTransport returns "tcp", "udp", or "both" depending on the endpoint protocol and UDP flag.
func (ep HomeEndpoint) RelayTransport() string {
	switch ep.Protocol {
	case HomeProtocolHysteria2:
		return "udp"
	case HomeProtocolShadowsocks:
		if ep.UDP {
			return "both"
		}
		return "tcp"
	case HomeProtocolSnell, HomeProtocolVLESS:
		return "tcp"
	default:
		return "tcp"
	}
}

func (s *Store) HomeCertsDir() string {
	return filepath.Join(s.stateDir, "home", "certs")
}

func (s *Store) LoadHomeGateway() (HomeGatewayConfig, error) {
	path := filepath.Join(s.stateDir, "home.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.homeCached && s.homeStamp == stamp {
		cp := CloneHomeGatewayConfig(s.homeCache)
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(path)
	if s.homeCached && s.homeStamp == stamp {
		return CloneHomeGatewayConfig(s.homeCache), nil
	}

	out := DefaultHomeGatewayConfig()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.homeCache = CloneHomeGatewayConfig(out)
		s.homeStamp = FileStamp{Exists: false}
		s.homeCached = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return DefaultHomeGatewayConfig(), fmt.Errorf("parse home.yaml: %w", err)
	}
	if out.Endpoints == nil {
		out.Endpoints = []HomeEndpoint{}
	} else {
		for i := range out.Endpoints {
			if out.Endpoints[i].AllowedLANs == nil {
				out.Endpoints[i].AllowedLANs = []string{}
			}
		}
	}
	if out.Tailscale.AdvertiseRoutes == nil {
		out.Tailscale.AdvertiseRoutes = []string{}
	}
	if out.Relay.Mappings == nil {
		out.Relay.Mappings = []HomeRelayMapping{}
	}
	s.homeCache = CloneHomeGatewayConfig(out)
	s.homeStamp = statFileStamp(path)
	s.homeCached = true
	return out, nil
}

func (s *Store) SaveHomeGateway(cfg HomeGatewayConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	cp := CloneHomeGatewayConfig(cfg)
	path := filepath.Join(s.stateDir, "home.yaml")
	if err := writeYAMLAtomic(path, cp, 0o600); err != nil {
		return err
	}
	s.homeCache = CloneHomeGatewayConfig(cp)
	s.homeStamp = statFileStamp(path)
	s.homeCached = true
	return nil
}
