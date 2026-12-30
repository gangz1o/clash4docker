package config

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
)

func NormalizeAndValidateHomeEndpoint(ep HomeEndpoint, existing *HomeEndpoint) (HomeEndpoint, error) {
	ep.ID = strings.TrimSpace(ep.ID)
	if ep.ID == "" {
		ep.ID = NewID("home")
	}
	if !isSafeID(ep.ID) {
		return ep, fmt.Errorf("回家入口 ID 非法: %q", ep.ID)
	}
	ep.Name = strings.TrimSpace(ep.Name)
	ep.Protocol = HomeProtocol(strings.ToLower(strings.TrimSpace(string(ep.Protocol))))
	switch ep.Protocol {
	case HomeProtocolSnell, HomeProtocolShadowsocks, HomeProtocolVLESS, HomeProtocolHysteria2:
	default:
		return ep, fmt.Errorf("不支持的协议 %q（仅支持 snell / shadowsocks / vless / hysteria2）", ep.Protocol)
	}
	if ep.Name == "" {
		ep.Name = defaultEndpointName(ep.Protocol)
	}
	if len([]rune(ep.Name)) > 48 {
		return ep, errors.New("入口名称不能超过 48 个字符")
	}

	ep.Listen = strings.TrimSpace(ep.Listen)
	if ep.Listen == "" {
		ep.Listen = "0.0.0.0"
	} else if _, err := netip.ParseAddr(ep.Listen); err != nil {
		return ep, fmt.Errorf("监听地址 %q 格式无效（例如 0.0.0.0、:: 或 127.0.0.1）", ep.Listen)
	}

	if ep.Port < 1 || ep.Port > 65535 {
		return ep, fmt.Errorf("监听端口 %d 无效（需在 1 ~ 65535 之间）", ep.Port)
	}

	ep.RouteMode = HomeRouteMode(strings.ToLower(strings.TrimSpace(string(ep.RouteMode))))
	if ep.RouteMode == "" {
		ep.RouteMode = HomeRouteLANOnly
	}
	switch ep.RouteMode {
	case HomeRouteLANOnly, HomeRouteHomeDirect, HomeRouteFullRules:
		ep.TargetGroup = ""
	case HomeRouteCustomGroup:
		ep.TargetGroup = strings.TrimSpace(ep.TargetGroup)
		if ep.TargetGroup == "" {
			return ep, errors.New("自定义策略组模式必须指定目标策略组")
		}
	default:
		return ep, fmt.Errorf("不支持的路由模式: %q", ep.RouteMode)
	}

	cleanedLANs := make([]string, 0, len(ep.AllowedLANs))
	seenLAN := map[string]bool{}
	for _, raw := range ep.AllowedLANs {
		cidr := strings.TrimSpace(raw)
		if cidr == "" {
			continue
		}
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return ep, fmt.Errorf("内网白名单网段 %q 格式无效（需为 CIDR，如 192.168.1.0/24）", cidr)
		}
		if !seenLAN[cidr] {
			seenLAN[cidr] = true
			cleanedLANs = append(cleanedLANs, cidr)
		}
	}
	ep.AllowedLANs = cleanedLANs

	switch ep.Protocol {
	case HomeProtocolSnell:
		if ep.SnellVersion == 0 {
			ep.SnellVersion = 4
		}
		if ep.SnellVersion < 3 || ep.SnellVersion > 6 {
			return ep, errors.New("Snell 协议版本仅支持 3 ~ 6（推荐 4）")
		}
		ep.PSK = strings.TrimSpace(ep.PSK)
		if ep.PSK == "" {
			ep.PSK = GenerateHomeSecret(24)
		}
	case HomeProtocolShadowsocks:
		ep.Cipher = strings.ToLower(strings.TrimSpace(ep.Cipher))
		if ep.Cipher == "" {
			ep.Cipher = DefaultSSCipher
		}
		if !isAllowedSSCipher(ep.Cipher) {
			return ep, fmt.Errorf("不支持的 Shadowsocks 加密方式: %q", ep.Cipher)
		}
		ep.Password = strings.TrimSpace(ep.Password)
		if ep.Password == "" {
			if strings.HasPrefix(ep.Cipher, "2022-") {
				ep.Password = GenerateSS2022Key(ep.Cipher)
			} else {
				ep.Password = GenerateHomeSecret(18)
			}
		} else if strings.HasPrefix(ep.Cipher, "2022-") {
			if err := validateSS2022Password(ep.Cipher, ep.Password); err != nil {
				return ep, err
			}
		}
	case HomeProtocolVLESS:
		if err := normalizeVLESSFields(&ep); err != nil {
			return ep, err
		}
	case HomeProtocolHysteria2:
		if err := normalizeHy2Fields(&ep, existing); err != nil {
			return ep, err
		}
	}
	return ep, nil
}

func normalizeVLESSFields(ep *HomeEndpoint) error {
	ep.UUID = strings.TrimSpace(ep.UUID)
	if ep.UUID == "" {
		ep.UUID = GenerateUUIDv4()
	} else if !isValidUUID(ep.UUID) {
		return fmt.Errorf("VLESS UUID %q 格式无效", ep.UUID)
	}
	ep.Flow = strings.TrimSpace(ep.Flow)
	if ep.Flow == "" {
		ep.Flow = DefaultVLESSFlow
	}
	ep.RealityDest = strings.TrimSpace(ep.RealityDest)
	if ep.RealityDest == "" {
		ep.RealityDest = DefaultRealityDest
	}
	destHost, destPort, err := net.SplitHostPort(ep.RealityDest)
	if err != nil || strings.TrimSpace(destHost) == "" || strings.TrimSpace(destPort) == "" {
		return fmt.Errorf("REALITY 目标地址 %q 需包含主机与端口（如 www.apple.com:443）", ep.RealityDest)
	}
	ep.RealitySNI = strings.TrimSpace(ep.RealitySNI)
	if ep.RealitySNI == "" {
		ep.RealitySNI = destHost
	}
	ep.RealityPrivKey = strings.TrimSpace(ep.RealityPrivKey)
	if ep.RealityPrivKey == "" {
		priv, pub, kErr := GenerateRealityKeypair()
		if kErr != nil {
			return kErr
		}
		ep.RealityPrivKey = priv
		ep.RealityPubKey = pub
	} else {
		pub, dErr := DeriveRealityPublicKey(ep.RealityPrivKey)
		if dErr != nil {
			return dErr
		}
		ep.RealityPubKey = pub
	}
	ep.RealityShortID = strings.ToLower(strings.TrimSpace(ep.RealityShortID))
	if ep.RealityShortID == "" {
		ep.RealityShortID = GenerateRealityShortID()
	} else if len(ep.RealityShortID) > 16 || len(ep.RealityShortID)%2 != 0 {
		return errors.New("REALITY Short ID 必须为 2~16 位偶数长度十六进制字符串")
	} else if _, err := hex.DecodeString(ep.RealityShortID); err != nil {
		return errors.New("REALITY Short ID 只能包含十六进制字符 (0-9, a-f)")
	}
	return nil
}

func normalizeHy2Fields(ep *HomeEndpoint, existing *HomeEndpoint) error {
	ep.UDP = true
	ep.Hy2Password = strings.TrimSpace(ep.Hy2Password)
	if ep.Hy2Password == "" {
		ep.Hy2Password = GenerateHomeSecret(18)
	}
	ep.Hy2SNI = strings.TrimSpace(ep.Hy2SNI)
	if ep.Hy2SNI == "" {
		ep.Hy2SNI = DefaultHy2SNI
	}
	ep.Hy2Obfs = strings.ToLower(strings.TrimSpace(ep.Hy2Obfs))
	if ep.Hy2Obfs != "" && ep.Hy2Obfs != "salamander" {
		return fmt.Errorf("Hysteria2 混淆仅支持留空或 salamander，收到 %q", ep.Hy2Obfs)
	}
	if ep.Hy2Obfs == "salamander" {
		ep.Hy2ObfsPass = strings.TrimSpace(ep.Hy2ObfsPass)
		if ep.Hy2ObfsPass == "" {
			ep.Hy2ObfsPass = GenerateHomeSecret(16)
		}
	} else {
		ep.Hy2ObfsPass = ""
	}
	if ep.Hy2UpMbps < 0 || ep.Hy2UpMbps > 100000 || ep.Hy2DownMbps < 0 || ep.Hy2DownMbps > 100000 {
		return errors.New("Hysteria2 带宽限制需在 0 ~ 100000 Mbps 之间")
	}
	// Preserve existing PEM cert/key when updating via JSON API (where PEM fields use json:"-").
	if existing != nil && ep.Hy2CertPEM == "" && ep.Hy2KeyPEM == "" && existing.Hy2CertPEM != "" && existing.Hy2KeyPEM != "" {
		if strings.EqualFold(strings.TrimSpace(existing.Hy2SNI), ep.Hy2SNI) {
			ep.Hy2CertPEM = existing.Hy2CertPEM
			ep.Hy2KeyPEM = existing.Hy2KeyPEM
			ep.Hy2CertSHA256 = existing.Hy2CertSHA256
		}
	}
	if ep.Hy2CertPEM == "" || ep.Hy2KeyPEM == "" {
		certPEM, keyPEM, fp, cErr := GenerateSelfSignedECDSACert(ep.Hy2SNI)
		if cErr != nil {
			return cErr
		}
		ep.Hy2CertPEM = certPEM
		ep.Hy2KeyPEM = keyPEM
		ep.Hy2CertSHA256 = fp
	} else if ep.Hy2CertSHA256 == "" {
		if blk, _ := pem.Decode([]byte(ep.Hy2CertPEM)); blk != nil {
			sum := sha256.Sum256(blk.Bytes)
			ep.Hy2CertSHA256 = FormatCertFingerprint(sum[:])
		}
	}
	return nil
}

func NormalizeAndValidateHomeConfig(cfg HomeGatewayConfig, existing *HomeGatewayConfig) (HomeGatewayConfig, error) {
	out := CloneHomeGatewayConfig(cfg)
	out.PublicHost = cleanHostInput(out.PublicHost)
	out.PublicIPv6Host = cleanHostInput(out.PublicIPv6Host)

	existingByID := map[string]HomeEndpoint{}
	if existing != nil {
		for _, ep := range existing.Endpoints {
			existingByID[ep.ID] = ep
		}
	}

	seenID := map[string]bool{}
	seenPort := map[int]string{}
	normalizedEndpoints := make([]HomeEndpoint, 0, len(out.Endpoints))
	for _, raw := range out.Endpoints {
		var prevPtr *HomeEndpoint
		if prev, ok := existingByID[raw.ID]; ok {
			p := prev
			prevPtr = &p
		}
		ep, err := NormalizeAndValidateHomeEndpoint(raw, prevPtr)
		if err != nil {
			return out, err
		}
		if seenID[ep.ID] {
			return out, fmt.Errorf("存在重复的回家入口 ID: %q", ep.ID)
		}
		seenID[ep.ID] = true
		if ep.Enabled {
			if conflictName, exists := seenPort[ep.Port]; exists {
				return out, fmt.Errorf("回家入口「%s」与「%s」监听端口 %d 冲突", ep.Name, conflictName, ep.Port)
			}
			seenPort[ep.Port] = ep.Name
		}
		normalizedEndpoints = append(normalizedEndpoints, ep)
	}
	out.Endpoints = normalizedEndpoints

	if err := validateHomeTailscale(&out.Tailscale); err != nil {
		return out, err
	}
	if err := validateHomeRelay(&out.Relay, out.Endpoints); err != nil {
		return out, err
	}
	return out, nil
}

func validateHomeTailscale(ts *HomeTailscaleConfig) error {
	ts.SocketPath = strings.TrimSpace(ts.SocketPath)
	ts.ControlURL = strings.TrimSpace(ts.ControlURL)
	if ts.ControlURL != "" {
		u, err := url.Parse(ts.ControlURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("Headscale / Tailscale 控制面地址无效: %q", ts.ControlURL)
		}
		ts.ControlURL = strings.TrimRight(u.String(), "/")
	}
	routes := make([]string, 0, len(ts.AdvertiseRoutes))
	seenRoute := map[string]bool{}
	for _, r := range ts.AdvertiseRoutes {
		c := strings.TrimSpace(r)
		if c == "" {
			continue
		}
		if _, err := netip.ParsePrefix(c); err != nil {
			return fmt.Errorf("Tailscale 广播子网 %q 格式无效", c)
		}
		if !seenRoute[c] {
			seenRoute[c] = true
			routes = append(routes, c)
		}
	}
	ts.AdvertiseRoutes = routes
	return nil
}

func validateHomeRelay(r *HomeRelayConfig, endpoints []HomeEndpoint) error {
	r.ServerAddr = strings.TrimSpace(r.ServerAddr)
	r.PublicHost = cleanHostInput(r.PublicHost)
	r.Token = strings.TrimSpace(r.Token)
	r.ServerName = strings.TrimSpace(r.ServerName)
	fp, err := NormalizeCertFingerprint(r.CertFingerprint)
	if err != nil {
		return err
	}
	r.CertFingerprint = fp
	if r.Token == "" && (r.Enabled || r.ServerAddr != "") {
		r.Token = "glr_" + GenerateHomeSecret(24)
	}
	if r.Enabled {
		if r.ServerAddr == "" {
			return errors.New("启用中继穿透时必须填写中继服务端地址（例如 vps.example.com:9443）")
		}
		host, port, err := net.SplitHostPort(r.ServerAddr)
		if err != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
			return fmt.Errorf("中继服务端地址 %q 必须包含主机和端口（如 vps.example.com:9443）", r.ServerAddr)
		}
	}

	validEps := map[string]HomeEndpoint{}
	for _, ep := range endpoints {
		validEps[ep.ID] = ep
	}
	cleanMappings := make([]HomeRelayMapping, 0, len(r.Mappings))
	usedRemotePorts := map[int]bool{}
	usedEpMapping := map[string]bool{}
	for _, m := range r.Mappings {
		m.EndpointID = strings.TrimSpace(m.EndpointID)
		ep, exists := validEps[m.EndpointID]
		if m.EndpointID == "" || !exists || usedEpMapping[m.EndpointID] {
			continue
		}
		listen := ep.EffectiveListen()
		if listen != "0.0.0.0" && listen != "::" && listen != "127.0.0.1" && listen != "::1" {
			return fmt.Errorf("入口「%s」已映射至中继，其监听地址必须为 0.0.0.0、::、127.0.0.1 或 ::1", ep.Name)
		}
		if m.RemotePort < 1 || m.RemotePort > 65535 {
			return fmt.Errorf("中继远端映射端口 %d 无效（需在 1 ~ 65535 之间）", m.RemotePort)
		}
		if usedRemotePorts[m.RemotePort] {
			return fmt.Errorf("中继远端端口 %d 存在重复映射", m.RemotePort)
		}
		usedRemotePorts[m.RemotePort] = true
		usedEpMapping[m.EndpointID] = true
		cleanMappings = append(cleanMappings, m)
	}
	r.Mappings = cleanMappings
	return nil
}

// ValidateHomePortConflicts ensures enabled Home endpoints do not collide with core Mihomo or control-plane ports.
func ValidateHomePortConflicts(cfg HomeGatewayConfig, settings Settings, extraReserved map[int]string) error {
	reserved := map[int]string{}
	add := func(p int, label string) {
		if p > 0 {
			reserved[p] = label
		}
	}
	for p, label := range extraReserved {
		add(p, label)
	}
	add(settings.Ports.HTTPPort, "HTTP 代理端口")
	add(settings.Ports.SocksPort, "SOCKS5 代理端口")
	add(settings.Ports.MixedPort, "Mixed 代理端口")
	add(settings.Ports.RedirPort, "Redir 透明代理端口")
	add(settings.Ports.TProxyPort, "TProxy 透明代理端口")

	for _, ep := range cfg.Endpoints {
		if !ep.Enabled {
			continue
		}
		if label, clash := reserved[ep.Port]; clash {
			return fmt.Errorf("回家入口「%s」的端口 %d 与 %s 冲突，请更换端口", ep.Name, ep.Port, label)
		}
	}
	return nil
}

func defaultEndpointName(proto HomeProtocol) string {
	switch proto {
	case HomeProtocolSnell:
		return "Home-Snell"
	case HomeProtocolShadowsocks:
		return "Home-SS"
	case HomeProtocolVLESS:
		return "Home-VLESS"
	case HomeProtocolHysteria2:
		return "Home-Hy2"
	default:
		return "Home"
	}
}

func isAllowedSSCipher(c string) bool {
	switch c {
	case "aes-128-gcm", "aes-256-gcm", "chacha20-ietf-poly1305",
		"2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
		return true
	default:
		return false
	}
}

func validateSS2022Password(cipher, password string) error {
	want := 16
	if strings.Contains(cipher, "256") || strings.Contains(cipher, "chacha20") {
		want = 32
	}
	raw, err := base64.StdEncoding.DecodeString(password)
	if err != nil || len(raw) != want {
		return fmt.Errorf("%s 密码必须为 %d 字节的标准 Base64 编码密钥（留空可自动生成）", cipher, want)
	}
	return nil
}

func isValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func cleanHostInput(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			s = u.Hostname()
		}
	}
	s = strings.TrimPrefix(strings.TrimSuffix(s, "]"), "[")
	return strings.TrimSpace(s)
}
