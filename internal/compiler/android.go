package compiler

import (
	"net"
	"net/netip"
	"net/url"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

var (
	androidDefaultPlainDNS = []string{"223.5.5.5", "119.29.29.29"}
	androidBootstrapDNS    = []string{"223.5.5.5", "119.29.29.29", "8.8.8.8"}
	androidIPDoHPrimary    = "https://223.5.5.5/dns-query"
	androidIPDoHSecondary  = "https://1.12.12.12/dns-query"

	androidTunSubnetV4 = netip.MustParsePrefix("198.19.0.0/30")
	androidFakeIPRange = netip.MustParsePrefix("198.18.0.0/15")
	androidTunV4Addr   = netip.MustParseAddr("198.19.0.1")
	androidTunDNSv4    = netip.MustParseAddr("198.19.0.2")
	androidTunSubnetV6 = netip.MustParsePrefix("fdfe:dcba:9876::/126")
)

// applyAndroidConstraints hardens a compiled Mihomo YAML for non-root Android APK execution
// with an unmodified standalone `libmihomo.so` binary (without CMFA's `-tags cmfa` patches):
//   - Strips `routing-mark` (SO_MARK -> EPERM without CAP_NET_ADMIN) and stale `interface-name`
//     at both top-level and per-proxy level, and keeps `tun.enable: false`.
//   - Ensures `bind-address` remains loopback-reachable so `go-daemon`'s 127.0.0.1 forwarder works.
//   - Rewrites `system` / `system://` / `dhcp://` DNS entries (which read nonexistent `/etc/resolv.conf`
//     on Android) to live Android underlying DNS IPs + reliable plain-IP fallbacks.
//   - Guarantees IP-only bootstrap `default-nameserver`, non-empty `nameserver`, and deadlock-free
//     `proxy-server-nameserver` (including IP-DoH so resolution works even if UDP/53 is blocked).
//   - Clamps `dns.fake-ip-range` when it overlaps the Android VPN TUN subnet (`198.19.0.0/30`).
//   - Appends an active Android Strict Private DNS hostname to `dns.fake-ip-filter`.
func applyAndroidConstraints(root *yaml.Node, s config.Settings, opts Options) error {
	if !opts.AndroidSandbox || root == nil || root.Kind != yaml.MappingNode {
		return nil
	}

	// 1. Non-root Android cannot use SO_MARK (`routing-mark`), stale desktop/router
	//    `interface-name`, or Mihomo's kernel `/dev/net/tun`.
	deleteMapKey(root, "routing-mark")
	deleteMapKey(root, "interface-name")
	if err := setMapScalar(root, "tun", map[string]any{"enable": false}); err != nil {
		return err
	}
	sanitizeAndroidProxies(root)
	if err := sanitizeAndroidBindAddress(root); err != nil {
		return err
	}

	// 2. Harden DNS configuration for Android standalone Mihomo.
	return applyAndroidDNSConstraints(root, s, opts)
}

func sanitizeAndroidProxies(root *yaml.Node) {
	proxiesNode, _ := findMapValue(root, "proxies")
	if proxiesNode == nil {
		return
	}
	if proxiesNode.Kind == yaml.AliasNode && proxiesNode.Alias != nil {
		proxiesNode = cloneNode(proxiesNode.Alias)
		setMapValue(root, "proxies", proxiesNode)
	}
	if proxiesNode.Kind != yaml.SequenceNode {
		return
	}
	for i, item := range proxiesNode.Content {
		if item.Kind == yaml.AliasNode && item.Alias != nil {
			item = cloneNode(item.Alias)
			proxiesNode.Content[i] = item
		}
		if item.Kind != yaml.MappingNode {
			continue
		}
		deleteMapKey(item, "routing-mark")
		deleteMapKey(item, "interface-name")
	}
}

func sanitizeAndroidBindAddress(root *yaml.Node) error {
	baNode, idx := findMapValue(root, "bind-address")
	if idx < 0 || baNode == nil || baNode.Kind != yaml.ScalarNode {
		return nil
	}
	val := strings.TrimSpace(baNode.Value)
	switch strings.ToLower(val) {
	case "", "*", "0.0.0.0", "::", "127.0.0.1", "::1", "localhost":
		return nil
	}
	fallback := "127.0.0.1"
	if alNode, _ := findMapValue(root, "allow-lan"); alNode != nil && strings.EqualFold(strings.TrimSpace(alNode.Value), "true") {
		fallback = "*"
	}
	return setMapScalar(root, "bind-address", fallback)
}

func applyAndroidDNSConstraints(root *yaml.Node, s config.Settings, opts Options) error {
	dnsNode, _ := findMapValue(root, "dns")
	if dnsNode == nil {
		return nil
	}
	if dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
		dnsNode = cloneNode(dnsNode.Alias)
		setMapValue(root, "dns", dnsNode)
	}
	if dnsNode.Kind != yaml.MappingNode {
		return nil
	}

	sysDNS := FilterAndroidSystemDNS(opts.AndroidSystemDNS)
	systemReplacements := mergeUniqueStrings(sysDNS, androidDefaultPlainDNS)
	bootstrapIPs := mergeUniqueStrings(sysDNS, androidBootstrapDNS)
	proxyFallback := mergeUniqueStrings(sysDNS, []string{"223.5.5.5", "119.29.29.29", androidIPDoHPrimary})
	nameserverFallback := mergeUniqueStrings(sysDNS, []string{androidIPDoHPrimary, androidIPDoHSecondary, "223.5.5.5"})

	// A. Rewrite `system` / `system://` / `dhcp://` across all DNS upstream sequences & policies.
	for _, seqKey := range []string{"nameserver", "fallback", "proxy-server-nameserver", "direct-nameserver"} {
		if err := rewriteAndroidDNSSequence(dnsNode, seqKey, systemReplacements, true); err != nil {
			return err
		}
	}
	if err := rewriteAndroidDNSSequence(dnsNode, "default-nameserver", systemReplacements, false); err != nil {
		return err
	}
	for _, mapKey := range []string{"nameserver-policy", "proxy-server-nameserver-policy"} {
		if err := rewriteAndroidDNSPolicyMap(dnsNode, mapKey, systemReplacements); err != nil {
			return err
		}
	}

	// B. Guarantee `default-nameserver` has valid IP-only bootstrap resolvers (and prefer live Android DNS first).
	if err := ensureAndroidDefaultNameserver(dnsNode, sysDNS, bootstrapIPs, s.DNS.Override); err != nil {
		return err
	}

	// C. Guarantee `nameserver` is non-empty and has a zero-bootstrap IP-DoH safety net when not user-overridden.
	if err := ensureAndroidNameserver(dnsNode, nameserverFallback, s.DNS.Override); err != nil {
		return err
	}

	// D. Guarantee `proxy-server-nameserver` can always resolve proxy node hostnames without bootstrapping loops.
	if err := ensureAndroidProxyServerNameserver(dnsNode, sysDNS, proxyFallback, s.DNS.Override); err != nil {
		return err
	}

	// E. Prevent `dns.fake-ip-range` from overlapping Android VPN TUN subnet 198.19.0.0/30 (e.g. 198.18.0.1/15).
	if err := clampAndroidFakeIPRange(dnsNode); err != nil {
		return err
	}

	// F. Exempt active Android Strict Private DNS DoT hostname from Fake-IP so netd connects to its real IP.
	if privHost := normalizeAndroidPrivateDNSHost(opts.AndroidPrivateDNSHost); privHost != "" {
		if err := ensureFakeIPFilterEntries(dnsNode, []string{privHost}); err != nil {
			return err
		}
	}

	return nil
}

// FilterAndroidSystemDNS normalizes raw Android LinkProperties DNS server strings and filters out
// loopback, unspecified, multicast, link-local (including IPv6 fe80::/10), Fake-IP, and virtual VPN DNS IPs.
func FilterAndroidSystemDNS(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		entry := strings.TrimSpace(item)
		if entry == "" {
			continue
		}
		var (
			addr netip.Addr
			port uint16
		)
		if ap, err := netip.ParseAddrPort(entry); err == nil {
			addr = ap.Addr().Unmap()
			port = ap.Port()
		} else if a, err := netip.ParseAddr(strings.Trim(entry, "[]")); err == nil {
			addr = a.Unmap()
		} else {
			continue
		}
		if !isUsableAndroidDNSAddr(addr) {
			continue
		}
		formatted := addr.String()
		if port > 0 && port != 53 {
			formatted = netip.AddrPortFrom(addr, port).String()
		}
		if _, dup := seen[formatted]; dup {
			continue
		}
		seen[formatted] = struct{}{}
		out = append(out, formatted)
	}
	return out
}

func isUsableAndroidDNSAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	a := addr.Unmap()
	if a.IsLoopback() || a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() {
		return false
	}
	if a.Is4() && (androidFakeIPRange.Contains(a) || androidTunSubnetV4.Contains(a)) {
		return false
	}
	if a.Is6() && androidTunSubnetV6.Contains(a) {
		return false
	}
	return true
}

func isAndroidBrokenDNSUpstream(entry string) (broken bool, hashTag string) {
	s := strings.TrimSpace(entry)
	if s == "" {
		return false, ""
	}
	base := s
	if idx := strings.IndexByte(s, '#'); idx >= 0 {
		base = strings.TrimSpace(s[:idx])
		hashTag = strings.TrimSpace(s[idx:])
	}
	lower := strings.ToLower(base)
	if lower == "system" || strings.HasPrefix(lower, "system://") || strings.HasPrefix(lower, "dhcp://") {
		return true, hashTag
	}
	return false, ""
}

// isLiteralIPDNSUpstream reports whether a Mihomo DNS server specification addresses a literal IP
// (plain IP, ip:port, udp://, tcp://, tls://, https://, quic://, h3://) rather than a domain name.
func isLiteralIPDNSUpstream(entry string) bool {
	s := strings.TrimSpace(entry)
	if s == "" {
		return false
	}
	if idx := strings.IndexByte(s, '#'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if s == "" {
		return false
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return isUsableAndroidDNSAddr(ap.Addr())
	}
	if a, err := netip.ParseAddr(strings.Trim(s, "[]")); err == nil {
		return isUsableAndroidDNSAddr(a)
	}
	if !strings.Contains(s, "://") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "udp", "tcp", "tls", "https", "quic", "h3":
	default:
		return false
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return false
	}
	a, err := netip.ParseAddr(host)
	return err == nil && isUsableAndroidDNSAddr(a)
}

func isPlainIPBootstrapUpstream(entry string) bool {
	s := strings.TrimSpace(entry)
	if s == "" || strings.Contains(s, "#") {
		return false
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return isUsableAndroidDNSAddr(ap.Addr())
	}
	if a, err := netip.ParseAddr(strings.Trim(s, "[]")); err == nil {
		return isUsableAndroidDNSAddr(a)
	}
	if !strings.Contains(s, "://") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "udp", "tcp", "tls", "https":
	default:
		return false
	}
	a, err := netip.ParseAddr(strings.TrimSpace(u.Hostname()))
	return err == nil && isUsableAndroidDNSAddr(a)
}

func expandAndroidDNSList(items, replacements []string, preserveTag bool) ([]string, bool) {
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items)+len(replacements))
	changed := false
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	for _, raw := range items {
		broken, tag := isAndroidBrokenDNSUpstream(raw)
		if !broken {
			add(raw)
			continue
		}
		changed = true
		for _, rep := range replacements {
			if preserveTag && tag != "" {
				add(rep + tag)
			} else {
				add(rep)
			}
		}
	}
	return out, changed
}

func readStringSequence(mapping *yaml.Node, key string) ([]string, bool) {
	node, idx := findMapValue(mapping, key)
	if idx < 0 || node == nil {
		return nil, false
	}
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		node = node.Alias
	}
	if node.Kind != yaml.SequenceNode {
		return nil, false
	}
	out := make([]string, 0, len(node.Content))
	for _, item := range node.Content {
		if item.Kind != yaml.ScalarNode {
			continue
		}
		if s := strings.TrimSpace(item.Value); s != "" {
			out = append(out, s)
		}
	}
	return out, true
}

func rewriteAndroidDNSSequence(dnsNode *yaml.Node, key string, replacements []string, preserveTag bool) error {
	items, ok := readStringSequence(dnsNode, key)
	if !ok {
		return nil
	}
	expanded, changed := expandAndroidDNSList(items, replacements, preserveTag)
	if !changed {
		return nil
	}
	return setMapScalar(dnsNode, key, expanded)
}

func rewriteAndroidDNSPolicyMap(dnsNode *yaml.Node, key string, replacements []string) error {
	polNode, idx := findMapValue(dnsNode, key)
	if idx < 0 || polNode == nil {
		return nil
	}
	if polNode.Kind == yaml.AliasNode && polNode.Alias != nil {
		polNode = cloneNode(polNode.Alias)
		setMapValue(dnsNode, key, polNode)
	}
	if polNode.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(polNode.Content); i += 2 {
		vNode := polNode.Content[i+1]
		if vNode.Kind == yaml.AliasNode && vNode.Alias != nil {
			vNode = cloneNode(vNode.Alias)
			polNode.Content[i+1] = vNode
		}
		switch vNode.Kind {
		case yaml.ScalarNode:
			if broken, _ := isAndroidBrokenDNSUpstream(vNode.Value); broken {
				expanded, _ := expandAndroidDNSList([]string{vNode.Value}, replacements, true)
				var encoded yaml.Node
				if len(expanded) == 1 {
					if err := encoded.Encode(expanded[0]); err != nil {
						return err
					}
				} else {
					if err := encoded.Encode(expanded); err != nil {
						return err
					}
				}
				polNode.Content[i+1] = &encoded
			}
		case yaml.SequenceNode:
			raw := make([]string, 0, len(vNode.Content))
			for _, item := range vNode.Content {
				if item.Kind == yaml.ScalarNode && strings.TrimSpace(item.Value) != "" {
					raw = append(raw, item.Value)
				}
			}
			expanded, changed := expandAndroidDNSList(raw, replacements, true)
			if changed {
				var encoded yaml.Node
				if err := encoded.Encode(expanded); err != nil {
					return err
				}
				polNode.Content[i+1] = &encoded
			}
		}
	}
	return nil
}

func ensureAndroidDefaultNameserver(dnsNode *yaml.Node, sysDNS, bootstrapIPs []string, userOverride bool) error {
	existing, _ := readStringSequence(dnsNode, "default-nameserver")
	valid := make([]string, 0, len(existing))
	for _, item := range existing {
		if isPlainIPBootstrapUpstream(item) {
			valid = append(valid, item)
		}
	}
	if len(valid) == 0 {
		return setMapScalar(dnsNode, "default-nameserver", bootstrapIPs)
	}
	if !userOverride && len(sysDNS) > 0 {
		// Prepend live Android physical network DNS so domain DoH/DoT bootstrapping works
		// even on Wi-Fi / cellular networks that block external UDP port 53.
		merged := mergeUniqueStrings(sysDNS, valid)
		if !stringSliceEqual(merged, existing) {
			return setMapScalar(dnsNode, "default-nameserver", merged)
		}
		return nil
	}
	if !stringSliceEqual(valid, existing) {
		return setMapScalar(dnsNode, "default-nameserver", valid)
	}
	return nil
}

func ensureAndroidNameserver(dnsNode *yaml.Node, fallback []string, userOverride bool) error {
	existing, _ := readStringSequence(dnsNode, "nameserver")
	if len(existing) == 0 {
		return setMapScalar(dnsNode, "nameserver", fallback)
	}
	if userOverride {
		return nil
	}
	for _, item := range existing {
		if isLiteralIPDNSUpstream(item) {
			return nil
		}
	}
	// Existing nameservers are all domain-based DoH/DoT: append an IP-DoH resolver
	// that requires zero bootstrap DNS and works over 443 even if UDP/53 is blocked.
	merged := mergeUniqueStrings(existing, []string{androidIPDoHPrimary})
	return setMapScalar(dnsNode, "nameserver", merged)
}

func ensureAndroidProxyServerNameserver(dnsNode *yaml.Node, sysDNS, proxyFallback []string, userOverride bool) error {
	existing, _ := readStringSequence(dnsNode, "proxy-server-nameserver")
	if len(existing) == 0 {
		return setMapScalar(dnsNode, "proxy-server-nameserver", proxyFallback)
	}
	if userOverride {
		return nil
	}
	for _, item := range existing {
		if isLiteralIPDNSUpstream(item) {
			if len(sysDNS) > 0 {
				merged := mergeUniqueStrings(sysDNS, existing)
				if !stringSliceEqual(merged, existing) {
					return setMapScalar(dnsNode, "proxy-server-nameserver", merged)
				}
			}
			return nil
		}
	}
	// Existing proxy-server-nameserver contains only domain-based DoH/DoT; add live Android DNS
	// (or plain-IP fallback) + IP-DoH so proxy server hostnames never deadlock.
	extras := mergeUniqueStrings(sysDNS, []string{"223.5.5.5", androidIPDoHPrimary})
	merged := mergeUniqueStrings(existing, extras)
	return setMapScalar(dnsNode, "proxy-server-nameserver", merged)
}

func clampAndroidFakeIPRange(dnsNode *yaml.Node) error {
	rangeNode, idx := findMapValue(dnsNode, "fake-ip-range")
	if idx < 0 || rangeNode == nil || rangeNode.Kind != yaml.ScalarNode {
		return nil
	}
	raw := strings.TrimSpace(rangeNode.Value)
	if raw == "" {
		return nil
	}
	pfx, err := netip.ParsePrefix(raw)
	if err != nil {
		return nil
	}
	if pfx.Contains(androidTunV4Addr) || pfx.Contains(androidTunDNSv4) {
		return setMapScalar(dnsNode, "fake-ip-range", "198.18.0.1/16")
	}
	return nil
}

func normalizeAndroidPrivateDNSHost(raw string) string {
	host := strings.TrimSpace(raw)
	if host == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	if host == "" {
		return ""
	}
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return ""
	}
	return host
}

func mergeUniqueStrings(groups ...[]string) []string {
	total := 0
	for _, g := range groups {
		total += len(g)
	}
	out := make([]string, 0, total)
	seen := make(map[string]struct{}, total)
	for _, g := range groups {
		for _, item := range g {
			s := strings.TrimSpace(item)
			if s == "" {
				continue
			}
			if _, dup := seen[s]; dup {
				continue
			}
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}

func stringSliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
