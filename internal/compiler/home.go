package compiler

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

const (
	HomeListenerPrefix = "glash_home_"
	HomeSubRulePrefix  = "glash_home_lan_"
)

var defaultTailscaleFakeIPFilters = []string{
	"+.tailscale.com",
	"+.tailscale.io",
	"+.ts.net",
	"login.tailscale.com",
	"controlplane.tailscale.com",
	"log.tailscale.io",
}

// applyHomeGateway injects enabled Home Gateway Mihomo listeners, per-listener LAN sub-rules,
// Hysteria2 TLS cert files, and optional Tailscale coexistence guards into the compiled YAML AST.
func applyHomeGateway(root *yaml.Node, homeCfg *config.HomeGatewayConfig, opts Options) error {
	if homeCfg == nil {
		return nil
	}

	if homeCfg.Tailscale.CoexistGuard {
		if err := applyHomeTailscaleCoexist(root, homeCfg.Tailscale); err != nil {
			return err
		}
	}

	if !homeCfg.HasAnyEnabledEndpoint() {
		return nil
	}

	existingGroups := collectProxyGroupNames(root)
	for _, ep := range homeCfg.Endpoints {
		if !ep.Enabled {
			continue
		}
		if err := applyHomeEndpointListener(root, ep, existingGroups, opts); err != nil {
			return err
		}
	}
	return nil
}

func applyHomeEndpointListener(
	root *yaml.Node,
	ep config.HomeEndpoint,
	existingGroups map[string]bool,
	opts Options,
) error {
	listenerName := HomeListenerPrefix + ep.ID
	payload := map[string]any{
		"name":   listenerName,
		"type":   string(ep.Protocol),
		"listen": ep.EffectiveListen(),
		"port":   ep.Port,
	}
	if opts.RoutingMark > 0 {
		payload["routing-mark"] = opts.RoutingMark
	}

	switch ep.RouteMode {
	case config.HomeRouteLANOnly, "":
		subRuleName := HomeSubRulePrefix + ep.ID
		rules := buildHomeLANSubRules(ep.EffectiveAllowedLANs())
		if err := upsertSubRule(root, subRuleName, rules); err != nil {
			return err
		}
		payload["rule"] = subRuleName
	case config.HomeRouteHomeDirect:
		payload["proxy"] = "DIRECT"
	case config.HomeRouteFullRules:
		// Leave rule/proxy unset so inbound traffic uses Mihomo's full routing ruleset.
	case config.HomeRouteCustomGroup:
		target := strings.TrimSpace(ep.TargetGroup)
		if target == "" {
			return fmt.Errorf("回家入口「%s」未指定目标策略组", ep.Name)
		}
		if target != "DIRECT" && target != "REJECT" && target != "REJECT-DROP" && !existingGroups[target] {
			return fmt.Errorf("回家入口「%s」绑定的策略组 %q 不存在于当前配置中", ep.Name, target)
		}
		payload["proxy"] = target
	}

	switch ep.Protocol {
	case config.HomeProtocolSnell:
		ver := ep.SnellVersion
		if ver == 0 {
			ver = 4
		}
		payload["psk"] = ep.PSK
		payload["version"] = ver
		payload["udp"] = ep.UDP
	case config.HomeProtocolShadowsocks:
		cipher := ep.Cipher
		if cipher == "" {
			cipher = config.DefaultSSCipher
		}
		payload["cipher"] = cipher
		payload["password"] = ep.Password
		payload["udp"] = ep.UDP
	case config.HomeProtocolVLESS:
		user := map[string]any{
			"username": "glash",
			"uuid":     ep.UUID,
		}
		if strings.TrimSpace(ep.Flow) != "" {
			user["flow"] = strings.TrimSpace(ep.Flow)
		}
		payload["users"] = []map[string]any{user}
		dest := ep.RealityDest
		if dest == "" {
			dest = config.DefaultRealityDest
		}
		sni := ep.RealitySNI
		if sni == "" {
			sni = config.DefaultRealitySNI
		}
		payload["reality-config"] = map[string]any{
			"dest":         dest,
			"private-key":  ep.RealityPrivKey,
			"short-id":     []string{ep.RealityShortID},
			"server-names": []string{sni},
		}
	case config.HomeProtocolHysteria2:
		certRel, keyRel, err := materializeHy2CertFiles(opts.ConfigDir, ep)
		if err != nil {
			return fmt.Errorf("写入 Hysteria2 证书失败: %w", err)
		}
		payload["users"] = map[string]string{
			"glash": ep.Hy2Password,
		}
		payload["certificate"] = certRel
		payload["private-key"] = keyRel
		payload["alpn"] = []string{"h3"}
		if ep.Hy2Obfs == "salamander" && ep.Hy2ObfsPass != "" {
			payload["obfs"] = "salamander"
			payload["obfs-password"] = ep.Hy2ObfsPass
		}
		if ep.Hy2UpMbps > 0 {
			payload["up"] = ep.Hy2UpMbps
		}
		if ep.Hy2DownMbps > 0 {
			payload["down"] = ep.Hy2DownMbps
		}
	default:
		return fmt.Errorf("不支持的回家入口协议: %s", ep.Protocol)
	}

	return upsertNamedMapping(root, "listeners", listenerName, payload)
}

func buildHomeLANSubRules(cidrs []string) []string {
	rules := make([]string, 0, len(cidrs)+4)
	for _, raw := range cidrs {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(c)
		if err != nil {
			continue
		}
		if prefix.Addr().Is6() {
			rules = append(rules, "IP-CIDR6,"+prefix.String()+",DIRECT,no-resolve")
		} else {
			rules = append(rules, "IP-CIDR,"+prefix.String()+",DIRECT,no-resolve")
		}
	}
	rules = append(rules,
		"DOMAIN-SUFFIX,local,DIRECT",
		"DOMAIN-SUFFIX,lan,DIRECT",
		"DOMAIN-SUFFIX,home.arpa,DIRECT",
		"MATCH,REJECT",
	)
	return rules
}

// MaterializeHomeCerts ensures PEM cert/key files exist on disk for all Hysteria2 endpoints
// (used before snapshot rollback validation so restored YAML cert paths remain valid).
func MaterializeHomeCerts(configDir string, cfg config.HomeGatewayConfig) error {
	for _, ep := range cfg.Endpoints {
		if ep.Protocol != config.HomeProtocolHysteria2 || ep.Hy2CertPEM == "" || ep.Hy2KeyPEM == "" {
			continue
		}
		if _, _, err := materializeHy2CertFiles(configDir, ep); err != nil {
			return err
		}
	}
	return nil
}

func materializeHy2CertFiles(configDir string, ep config.HomeEndpoint) (certRel, keyRel string, err error) {
	certRel = filepath.ToSlash(filepath.Join("glash", "home", "certs", ep.ID+".crt"))
	keyRel = filepath.ToSlash(filepath.Join("glash", "home", "certs", ep.ID+".key"))
	if strings.TrimSpace(configDir) == "" {
		return certRel, keyRel, nil
	}
	if ep.Hy2CertPEM == "" || ep.Hy2KeyPEM == "" {
		return "", "", fmt.Errorf("入口「%s」缺少 Hysteria2 证书内容", ep.Name)
	}
	certsDir := filepath.Join(configDir, "glash", "home", "certs")
	if err := os.MkdirAll(certsDir, 0o700); err != nil {
		return "", "", err
	}
	certPath := filepath.Join(certsDir, ep.ID+".crt")
	keyPath := filepath.Join(certsDir, ep.ID+".key")
	if err := writeFileIfChanged(certPath, []byte(ep.Hy2CertPEM), 0o600); err != nil {
		return "", "", err
	}
	if err := writeFileIfChanged(keyPath, []byte(ep.Hy2KeyPEM), 0o600); err != nil {
		return "", "", err
	}
	return certRel, keyRel, nil
}

func writeFileIfChanged(path string, content []byte, perm os.FileMode) error {
	if existing, err := os.ReadFile(path); err == nil && string(existing) == string(content) {
		return nil
	}
	return config.WriteFileAtomic(path, content, perm)
}

func upsertSubRule(root *yaml.Node, name string, rules []string) error {
	srNode, _ := findMapValue(root, "sub-rules")
	if srNode != nil && srNode.Kind == yaml.AliasNode && srNode.Alias != nil {
		srNode = cloneNode(srNode.Alias)
		setMapValue(root, "sub-rules", srNode)
	}
	if srNode == nil || srNode.Kind != yaml.MappingNode {
		srNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		setMapValue(root, "sub-rules", srNode)
	}
	srNode.Style = 0
	return setMapScalar(srNode, name, rules)
}

func collectProxyGroupNames(root *yaml.Node) map[string]bool {
	out := map[string]bool{}
	groupsNode, _ := findMapValue(root, "proxy-groups")
	if groupsNode == nil || groupsNode.Kind != yaml.SequenceNode {
		return out
	}
	for _, item := range groupsNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if name := strings.TrimSpace(readStrKey(item, "name")); name != "" {
			out[name] = true
		}
	}
	return out
}

func applyHomeTailscaleCoexist(root *yaml.Node, ts config.HomeTailscaleConfig) error {
	extraDomains := append([]string{}, defaultTailscaleFakeIPFilters...)
	var customHost string
	if rawURL := strings.TrimSpace(ts.ControlURL); rawURL != "" {
		if u, err := url.Parse(rawURL); err == nil && u.Hostname() != "" {
			if _, ipErr := netip.ParseAddr(u.Hostname()); ipErr != nil {
				customHost = u.Hostname()
				extraDomains = append(extraDomains, customHost)
			}
		}
	}

	if dnsNode, _ := findMapValue(root, "dns"); dnsNode != nil {
		if dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
			dnsNode = cloneNode(dnsNode.Alias)
			setMapValue(root, "dns", dnsNode)
		}
		if dnsNode.Kind == yaml.MappingNode {
			if err := ensureFakeIPFilterEntries(dnsNode, extraDomains); err != nil {
				return err
			}
		}
	}

	if tunNode, _ := findMapValue(root, "tun"); tunNode != nil {
		if tunNode.Kind == yaml.AliasNode && tunNode.Alias != nil {
			tunNode = cloneNode(tunNode.Alias)
			setMapValue(root, "tun", tunNode)
		}
		if tunNode.Kind == yaml.MappingNode {
			en, _ := findMapValue(tunNode, "enable")
			if en != nil && strings.EqualFold(strings.TrimSpace(en.Value), "true") {
				if err := ensureStringSeqEntries(tunNode, "route-exclude-address", []string{
					"100.64.0.0/10",
					"fd7a:115c:a1e0::/48",
				}); err != nil {
					return err
				}
				if err := ensureStringSeqEntries(tunNode, "exclude-interface", []string{"tailscale0"}); err != nil {
					return err
				}
			}
		}
	}

	if ts.DirectRules {
		directRules := []string{
			"IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
			"IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve",
			"DOMAIN-SUFFIX,ts.net,DIRECT",
		}
		if customHost != "" {
			directRules = append(directRules, "DOMAIN,"+customHost+",DIRECT")
		}
		prependUniqueRules(root, directRules)
	}
	return nil
}

func ensureStringSeqEntries(mapNode *yaml.Node, key string, required []string) error {
	if mapNode == nil || mapNode.Kind != yaml.MappingNode || len(required) == 0 {
		return nil
	}
	seqNode, idx := findMapValue(mapNode, key)
	if seqNode != nil && seqNode.Kind == yaml.AliasNode && seqNode.Alias != nil {
		seqNode = cloneNode(seqNode.Alias)
		setMapValue(mapNode, key, seqNode)
	}
	if idx < 0 || seqNode == nil || seqNode.Kind != yaml.SequenceNode {
		return setMapScalar(mapNode, key, required)
	}
	seen := make(map[string]struct{}, len(seqNode.Content))
	for _, item := range seqNode.Content {
		if item.Kind == yaml.ScalarNode {
			seen[strings.ToLower(strings.TrimSpace(item.Value))] = struct{}{}
		}
	}
	for _, entry := range required {
		k := strings.ToLower(strings.TrimSpace(entry))
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		seqNode.Content = append(seqNode.Content, &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: entry,
		})
	}
	return nil
}

func prependUniqueRules(root *yaml.Node, rules []string) {
	if len(rules) == 0 {
		return
	}
	existing := map[string]bool{}
	if rulesNode, _ := findMapValue(root, "rules"); rulesNode != nil && rulesNode.Kind == yaml.SequenceNode {
		for _, item := range rulesNode.Content {
			if item.Kind == yaml.ScalarNode {
				existing[strings.ToLower(strings.TrimSpace(item.Value))] = true
			}
		}
	}
	toAdd := make([]string, 0, len(rules))
	for _, r := range rules {
		if !existing[strings.ToLower(strings.TrimSpace(r))] {
			toAdd = append(toAdd, r)
		}
	}
	if len(toAdd) > 0 {
		prependRules(root, toAdd)
	}
}
