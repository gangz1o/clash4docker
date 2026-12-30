package home

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
)

type ExportBundle struct {
	EndpointID   string   `json:"endpointId"`
	EndpointName string   `json:"endpointName"`
	Protocol     string   `json:"protocol"`
	Channel      string   `json:"channel"`
	Host         string   `json:"host"`
	Port         int      `json:"port"`
	ShareURI     string   `json:"shareUri,omitempty"`
	QRPayload    string   `json:"qrPayload"`
	QRLabel      string   `json:"qrLabel"`
	SurgeLine    string   `json:"surgeLine,omitempty"`
	SurgeNote    string   `json:"surgeNote,omitempty"`
	ClashYAML    string   `json:"clashYaml"`
	ClashRules   []string `json:"clashRules"`
	SurgeRules   []string `json:"surgeRules"`
	Warnings     []string `json:"warnings,omitempty"`
}

// BuildEndpointExport renders client-ready connection artifacts (URI, QR payload, Surge line,
// Clash/Mihomo YAML, and phone-side LAN routing rules) for the chosen host & port channel.
func BuildEndpointExport(ep config.HomeEndpoint, channel, host string, port int, lanSubnets []string) ExportBundle {
	host = strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(host), "]"), "[")
	if host == "" {
		host = "<YOUR_HOME_HOST>"
	}
	if port <= 0 {
		port = ep.Port
	}
	name := strings.TrimSpace(ep.Name)
	if name == "" {
		name = "Home"
	}

	bundle := ExportBundle{
		EndpointID:   ep.ID,
		EndpointName: name,
		Protocol:     string(ep.Protocol),
		Channel:      channel,
		Host:         host,
		Port:         port,
	}

	if host == "<YOUR_HOME_HOST>" {
		bundle.Warnings = append(bundle.Warnings, "尚未检测到或配置访问地址，导出结果中的 <YOUR_HOME_HOST> 请替换为你的公网 IP / DDNS / 中继域名。")
	}
	if isIPv6Host(host) && ep.EffectiveListen() == "0.0.0.0" {
		bundle.Warnings = append(bundle.Warnings, "当前使用 IPv6 地址访问，但该入口监听地址为 0.0.0.0（仅 IPv4），建议改为 :: 以开启双栈监听。")
	}

	uriHost := formatURIHost(host)
	yamlHost := quoteYAMLScalar(host)
	surgeHost := formatSurgeHost(host)
	escapedName := url.QueryEscape(name)

	switch ep.Protocol {
	case config.HomeProtocolSnell:
		ver := ep.SnellVersion
		if ver == 0 {
			ver = 4
		}
		bundle.SurgeLine = fmt.Sprintf("%s = snell, %s, %d, psk=%s, version=%d, reuse=true",
			name, surgeHost, port, ep.PSK, ver)
		bundle.ClashYAML = strings.Join([]string{
			fmt.Sprintf("- name: %s", quoteYAMLScalar(name)),
			"  type: snell",
			fmt.Sprintf("  server: %s", yamlHost),
			fmt.Sprintf("  port: %d", port),
			fmt.Sprintf("  psk: %s", quoteYAMLScalar(ep.PSK)),
			fmt.Sprintf("  version: %d", ver),
			fmt.Sprintf("  udp: %t", ep.UDP),
		}, "\n")
		bundle.QRPayload = bundle.SurgeLine
		bundle.QRLabel = "Surge 节点配置行（Snell 无标准 URI，可直接复制导入 Surge / Stash / Clash）"

	case config.HomeProtocolShadowsocks:
		cipher := ep.Cipher
		if cipher == "" {
			cipher = config.DefaultSSCipher
		}
		userInfo := base64.StdEncoding.EncodeToString([]byte(cipher + ":" + ep.Password))
		bundle.ShareURI = fmt.Sprintf("ss://%s@%s:%d#%s", userInfo, uriHost, port, escapedName)
		bundle.QRPayload = bundle.ShareURI
		bundle.QRLabel = "Shadowsocks 通用分享链接（支持 Shadowrocket / Clash / Surge / Loon / v2rayN）"
		if strings.HasPrefix(cipher, "2022-") {
			bundle.SurgeNote = "Surge iOS/Mac 对 Shadowsocks 2022 加密支持视版本而定，如遇不兼容可切换为 aes-256-gcm 或使用 Snell。"
		}
		bundle.SurgeLine = fmt.Sprintf("%s = ss, %s, %d, encrypt-method=%s, password=%s, udp-relay=%t",
			name, surgeHost, port, cipher, ep.Password, ep.UDP)
		bundle.ClashYAML = strings.Join([]string{
			fmt.Sprintf("- name: %s", quoteYAMLScalar(name)),
			"  type: ss",
			fmt.Sprintf("  server: %s", yamlHost),
			fmt.Sprintf("  port: %d", port),
			fmt.Sprintf("  cipher: %s", cipher),
			fmt.Sprintf("  password: %s", quoteYAMLScalar(ep.Password)),
			fmt.Sprintf("  udp: %t", ep.UDP),
		}, "\n")

	case config.HomeProtocolVLESS:
		sni := ep.RealitySNI
		if sni == "" {
			sni = config.DefaultRealitySNI
		}
		flow := strings.TrimSpace(ep.Flow)
		q := url.Values{}
		q.Set("encryption", "none")
		q.Set("security", "reality")
		q.Set("type", "tcp")
		q.Set("sni", sni)
		q.Set("fp", "chrome")
		q.Set("pbk", ep.RealityPubKey)
		q.Set("sid", ep.RealityShortID)
		if flow != "" {
			q.Set("flow", flow)
		}
		bundle.ShareURI = fmt.Sprintf("vless://%s@%s:%d?%s#%s", ep.UUID, uriHost, port, q.Encode(), escapedName)
		bundle.QRPayload = bundle.ShareURI
		bundle.QRLabel = "VLESS-REALITY 通用分享链接（支持 Shadowrocket / Clash / FlClash / v2rayN / Hiddify）"
		bundle.SurgeNote = "Surge 原生暂不支持 VLESS-REALITY，Surge 用户建议新建一个 Snell 或 Hysteria2 回家入口。"
		lines := []string{
			fmt.Sprintf("- name: %s", quoteYAMLScalar(name)),
			"  type: vless",
			fmt.Sprintf("  server: %s", yamlHost),
			fmt.Sprintf("  port: %d", port),
			fmt.Sprintf("  uuid: %s", ep.UUID),
			"  network: tcp",
			"  tls: true",
			"  udp: true",
			fmt.Sprintf("  servername: %s", quoteYAMLScalar(sni)),
			"  client-fingerprint: chrome",
		}
		if flow != "" {
			lines = append(lines, fmt.Sprintf("  flow: %s", flow))
		}
		lines = append(lines,
			"  reality-opts:",
			fmt.Sprintf("    public-key: %s", ep.RealityPubKey),
			fmt.Sprintf("    short-id: %s", quoteYAMLScalar(ep.RealityShortID)),
		)
		bundle.ClashYAML = strings.Join(lines, "\n")

	case config.HomeProtocolHysteria2:
		sni := ep.Hy2SNI
		if sni == "" {
			sni = config.DefaultHy2SNI
		}
		q := url.Values{}
		q.Set("sni", sni)
		q.Set("insecure", "1")
		if ep.Hy2CertSHA256 != "" {
			q.Set("pinSHA256", strings.ToLower(strings.ReplaceAll(ep.Hy2CertSHA256, ":", "")))
		}
		if ep.Hy2Obfs == "salamander" && ep.Hy2ObfsPass != "" {
			q.Set("obfs", "salamander")
			q.Set("obfs-password", ep.Hy2ObfsPass)
		}
		bundle.ShareURI = fmt.Sprintf("hysteria2://%s@%s:%d/?%s#%s",
			url.UserPassword(ep.Hy2Password, "").Username(), uriHost, port, q.Encode(), escapedName)
		bundle.QRPayload = bundle.ShareURI
		bundle.QRLabel = "Hysteria2 通用分享链接（支持 Shadowrocket / Clash / Surge 5+ / Loon / Stash）"

		surgeParts := []string{
			fmt.Sprintf("%s = hysteria2", name),
			surgeHost,
			strconv.Itoa(port),
			"password=" + ep.Hy2Password,
			"sni=" + sni,
			"skip-cert-verify=true",
		}
		if ep.Hy2DownMbps > 0 {
			surgeParts = append(surgeParts, fmt.Sprintf("download-bandwidth=%d", ep.Hy2DownMbps))
		}
		bundle.SurgeLine = strings.Join(surgeParts, ", ")

		lines := []string{
			fmt.Sprintf("- name: %s", quoteYAMLScalar(name)),
			"  type: hysteria2",
			fmt.Sprintf("  server: %s", yamlHost),
			fmt.Sprintf("  port: %d", port),
			fmt.Sprintf("  password: %s", quoteYAMLScalar(ep.Hy2Password)),
			fmt.Sprintf("  sni: %s", quoteYAMLScalar(sni)),
			"  skip-cert-verify: true",
		}
		if ep.Hy2CertSHA256 != "" {
			lines = append(lines, fmt.Sprintf("  fingerprint: %s", quoteYAMLScalar(strings.ToLower(strings.ReplaceAll(ep.Hy2CertSHA256, ":", "")))))
		}
		if ep.Hy2Obfs == "salamander" && ep.Hy2ObfsPass != "" {
			lines = append(lines,
				"  obfs: salamander",
				fmt.Sprintf("  obfs-password: %s", quoteYAMLScalar(ep.Hy2ObfsPass)),
			)
		}
		if ep.Hy2UpMbps > 0 {
			lines = append(lines, fmt.Sprintf("  up: %d Mbps", ep.Hy2UpMbps))
		}
		if ep.Hy2DownMbps > 0 {
			lines = append(lines, fmt.Sprintf("  down: %d Mbps", ep.Hy2DownMbps))
		}
		bundle.ClashYAML = strings.Join(lines, "\n")
	}

	// Build phone-side routing rule snippets for accessing home LAN via this node.
	cidrs := lanSubnets
	if len(cidrs) == 0 {
		if len(ep.AllowedLANs) > 0 {
			cidrs = ep.AllowedLANs
		} else {
			cidrs = []string{"192.168.1.0/24"}
		}
	}
	bundle.ClashRules = make([]string, 0, len(cidrs))
	bundle.SurgeRules = make([]string, 0, len(cidrs))
	for _, raw := range cidrs {
		p, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil {
			continue
		}
		if p.Addr().Is6() {
			bundle.ClashRules = append(bundle.ClashRules, fmt.Sprintf("- IP-CIDR6,%s,%s,no-resolve", p.String(), name))
			bundle.SurgeRules = append(bundle.SurgeRules, fmt.Sprintf("IP-CIDR6,%s,%s,no-resolve", p.String(), name))
		} else {
			bundle.ClashRules = append(bundle.ClashRules, fmt.Sprintf("- IP-CIDR,%s,%s,no-resolve", p.String(), name))
			bundle.SurgeRules = append(bundle.SurgeRules, fmt.Sprintf("IP-CIDR,%s,%s,no-resolve", p.String(), name))
		}
	}

	return bundle
}

// BuildRelayDeployCommands generates ready-to-run VPS deployment commands for glash-relay / glashd relay-server.
func BuildRelayDeployCommands(cfg config.HomeRelayConfig) map[string]string {
	listenPort := "9443"
	if cfg.ServerAddr != "" {
		if _, p, err := net.SplitHostPort(cfg.ServerAddr); err == nil && p != "" {
			listenPort = p
		}
	}
	token := cfg.Token
	if token == "" {
		token = "<YOUR_RELAY_TOKEN>"
	}
	allowRange := "20000-29999"
	if len(cfg.Mappings) > 0 {
		minP, maxP := cfg.Mappings[0].RemotePort, cfg.Mappings[0].RemotePort
		for _, m := range cfg.Mappings[1:] {
			if m.RemotePort < minP {
				minP = m.RemotePort
			}
			if m.RemotePort > maxP {
				maxP = m.RemotePort
			}
		}
		if minP > 0 && maxP >= minP {
			allowRange = fmt.Sprintf("%d-%d", minP, maxP)
		}
	}

	dockerCmd := fmt.Sprintf(
		"docker run -d --name glash-relay --restart unless-stopped --network host \\\n  -v ./relay-data:/data \\\n  gangz1o/glash:latest /app/glashd relay-server \\\n  --listen :%s --token %s --allow-ports %s --data-dir /data",
		listenPort, shellSingleQuote(token), allowRange,
	)
	cliCmd := fmt.Sprintf(
		"glash-relay --listen :%s --token %s --allow-ports %s --data-dir ./relay-data",
		listenPort, shellSingleQuote(token), allowRange,
	)
	return map[string]string{
		"docker": dockerCmd,
		"cli":    cliCmd,
	}
}

// BuildTailscaleCommands generates Tailscale/Headscale setup commands tailored to detected LAN subnets.
func BuildTailscaleCommands(ts config.HomeTailscaleConfig, detectedSubnets []string) map[string]string {
	routes := ts.AdvertiseRoutes
	if len(routes) == 0 {
		routes = detectedSubnets
	}
	if len(routes) == 0 {
		routes = []string{"192.168.1.0/24"}
	}
	routeCSV := strings.Join(routes, ",")
	loginArg := ""
	if strings.TrimSpace(ts.ControlURL) != "" {
		loginArg = " --login-server=" + shellSingleQuote(strings.TrimSpace(ts.ControlURL))
	}
	upCmd := fmt.Sprintf("tailscale up --advertise-routes=%s --accept-dns=false%s", routeCSV, loginArg)
	exitCmd := fmt.Sprintf("tailscale up --advertise-routes=%s --advertise-exit-node --accept-dns=false%s", routeCSV, loginArg)
	return map[string]string{
		"subnetRouter": upCmd,
		"exitNode":     exitCmd,
	}
}

func isIPv6Host(host string) bool {
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Is6()
}

func formatURIHost(host string) string {
	if isIPv6Host(host) {
		return "[" + host + "]"
	}
	return host
}

func formatSurgeHost(host string) string {
	return host
}

func quoteYAMLScalar(s string) string {
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return `"` + escaped + `"`
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
