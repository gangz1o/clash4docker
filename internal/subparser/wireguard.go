package subparser

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// extractWireGuardBlocks parses one or more WireGuard INI configuration blocks
// (`[Interface] ... [Peer] ...`) embedded in text and returns parsed Mihomo wireguard
// proxy maps, per-block warnings, and the remaining non-WireGuard lines.
func extractWireGuardBlocks(text string) ([]map[string]any, []string, string) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var nodes []map[string]any
	var warnings []string
	var remain []string

	i := 0
	for i < len(lines) {
		trimmed := strings.TrimSpace(lines[i])
		if !strings.EqualFold(trimmed, "[Interface]") {
			remain = append(remain, lines[i])
			i++
			continue
		}

		// Inspect an immediately preceding comment line (if any) as an optional friendly name.
		hintName := ""
		if len(remain) > 0 {
			prev := strings.TrimSpace(remain[len(remain)-1])
			if strings.HasPrefix(prev, "#") || strings.HasPrefix(prev, ";") {
				cand := strings.TrimSpace(strings.TrimLeft(prev, "#;"))
				if cand != "" && !strings.Contains(cand, "://") {
					hintName = cand
					remain = remain[:len(remain)-1]
				}
			}
		}

		blockLines := []string{lines[i]}
		i++
		for i < len(lines) {
			cur := strings.TrimSpace(lines[i])
			if strings.EqualFold(cur, "[Interface]") {
				break
			}
			if cur != "" && !strings.HasPrefix(cur, "#") && !strings.HasPrefix(cur, ";") &&
				!strings.HasPrefix(cur, "[") && !strings.Contains(cur, "=") {
				// Encountered a non-INI line (e.g. a share URI right after the WG block).
				break
			}
			blockLines = append(blockLines, lines[i])
			i++
		}

		node, err := parseWireGuardINIBlock(blockLines, hintName)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("WireGuard 配置解析失败: %v", err))
			continue
		}
		nodes = append(nodes, node)
	}

	return nodes, warnings, strings.Join(remain, "\n")
}

func parseWireGuardINIBlock(lines []string, hintName string) (map[string]any, error) {
	section := ""
	iface := map[string]string{}
	peer := map[string]string{}
	inlineName := ""

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			c := strings.TrimSpace(strings.TrimLeft(line, "#;"))
			lower := strings.ToLower(c)
			if strings.HasPrefix(lower, "name:") || strings.HasPrefix(lower, "name=") {
				inlineName = strings.TrimSpace(c[5:])
			}
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		// Strip trailing inline comments (only preceded by whitespace so base64 values remain intact).
		if idx := strings.Index(line, " #"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		switch section {
		case "interface":
			iface[key] = val
		case "peer":
			peer[key] = val
		}
	}

	privKey := iface["privatekey"]
	pubKey := peer["publickey"]
	endpoint := peer["endpoint"]
	if privKey == "" {
		return nil, fmt.Errorf("缺少 [Interface] PrivateKey")
	}
	if pubKey == "" {
		return nil, fmt.Errorf("缺少 [Peer] PublicKey")
	}
	if endpoint == "" {
		return nil, fmt.Errorf("缺少 [Peer] Endpoint")
	}
	server, port, err := splitHostPort(endpoint)
	if err != nil {
		return nil, fmt.Errorf("Endpoint 格式无效: %w", err)
	}

	ipv4, ipv6 := splitWireGuardAddresses(iface["address"])
	if ipv4 == "" && ipv6 == "" {
		return nil, fmt.Errorf("缺少 [Interface] Address")
	}

	name := firstNonEmpty(inlineName, hintName, fmt.Sprintf("WG-%s:%d", server, port))
	node := map[string]any{
		"name":        name,
		"type":        "wireguard",
		"server":      server,
		"port":        port,
		"private-key": privKey,
		"public-key":  pubKey,
		"udp":         true,
	}
	if ipv4 != "" {
		node["ip"] = ipv4
	}
	if ipv6 != "" {
		node["ipv6"] = ipv6
	}
	if psk := peer["presharedkey"]; psk != "" {
		node["pre-shared-key"] = psk
	}
	if mtuStr := iface["mtu"]; mtuStr != "" {
		if mtu, err := strconv.Atoi(mtuStr); err == nil && mtu > 0 {
			node["mtu"] = mtu
		}
	}
	if dnsList := parseCSVList(iface["dns"]); len(dnsList) > 0 {
		node["dns"] = dnsList
		node["remote-dns-resolve"] = true
	}
	if resRaw := firstNonEmpty(peer["reserved"], iface["reserved"]); resRaw != "" {
		if res := parseWireGuardReserved(resRaw); len(res) > 0 {
			node["reserved"] = res
		}
	}
	return node, nil
}

func parseWireGuardURI(line string) (map[string]any, error) {
	normalized := line
	lower := strings.ToLower(normalized)
	if strings.HasPrefix(lower, "wg://") {
		normalized = "wireguard://" + normalized[5:]
	}
	u, err := url.Parse(normalized)
	if err != nil {
		return nil, err
	}
	server := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if server == "" || err != nil || port <= 0 {
		return nil, fmt.Errorf("invalid wireguard host/port")
	}
	privKey := strings.TrimSpace(u.User.Username())
	if unesc, uErr := url.PathUnescape(privKey); uErr == nil {
		privKey = unesc
	}
	q := u.Query()
	pubKey := firstNonEmpty(q.Get("publickey"), q.Get("public-key"), q.Get("peer_public_key"))
	if privKey == "" || pubKey == "" {
		return nil, fmt.Errorf("missing wireguard privatekey or publickey")
	}
	ipv4, ipv6 := splitWireGuardAddresses(firstNonEmpty(q.Get("address"), q.Get("ip")))
	if ipv4 == "" && ipv6 == "" {
		return nil, fmt.Errorf("missing wireguard address")
	}
	name := strings.TrimSpace(u.Fragment)
	if name == "" {
		name = fmt.Sprintf("WG-%s:%d", server, port)
	}
	node := map[string]any{
		"name":        name,
		"type":        "wireguard",
		"server":      server,
		"port":        port,
		"private-key": privKey,
		"public-key":  pubKey,
		"udp":         true,
	}
	if ipv4 != "" {
		node["ip"] = ipv4
	}
	if ipv6 != "" {
		node["ipv6"] = ipv6
	}
	if psk := firstNonEmpty(q.Get("presharedkey"), q.Get("pre-shared-key")); psk != "" {
		node["pre-shared-key"] = psk
	}
	if mtuStr := strings.TrimSpace(q.Get("mtu")); mtuStr != "" {
		if mtu, err := strconv.Atoi(mtuStr); err == nil && mtu > 0 {
			node["mtu"] = mtu
		}
	}
	if resRaw := strings.TrimSpace(q.Get("reserved")); resRaw != "" {
		if res := parseWireGuardReserved(resRaw); len(res) > 0 {
			node["reserved"] = res
		}
	}
	if dnsList := parseCSVList(q.Get("dns")); len(dnsList) > 0 {
		node["dns"] = dnsList
		node["remote-dns-resolve"] = true
	}
	return node, nil
}

func splitWireGuardAddresses(raw string) (ipv4, ipv6 string) {
	for _, part := range strings.Split(raw, ",") {
		addr := strings.TrimSpace(part)
		if addr == "" {
			continue
		}
		host := addr
		if slash := strings.IndexByte(host, '/'); slash >= 0 {
			host = host[:slash]
		}
		ip := net.ParseIP(host)
		if ip == nil {
			continue
		}
		if ip.To4() != nil {
			if ipv4 == "" {
				ipv4 = addr
			}
		} else {
			if ipv6 == "" {
				ipv6 = addr
			}
		}
	}
	return ipv4, ipv6
}

func parseWireGuardReserved(raw string) []int {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if strings.Contains(s, ",") {
		parts := strings.Split(s, ",")
		out := make([]int, 0, len(parts))
		for _, p := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || n < 0 || n > 255 {
				return nil
			}
			out = append(out, n)
		}
		return out
	}
	// Try base64-encoded 3-byte WARP client_id / reserved value.
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding} {
		if b, err := enc.DecodeString(s); err == nil && len(b) == 3 {
			return []int{int(b[0]), int(b[1]), int(b[2])}
		}
	}
	return nil
}

// parseResidentialShorthand parses common residential proxy shorthand lines such as:
// - `1.2.3.4:1080:user:pass` (defaults to socks5)
// - `socks5:1.2.3.4:1080:user:pass` / `http:1.2.3.4:8080:user:pass`
// - `1.2.3.4:1080:user:pass#US-Home`
func parseResidentialShorthand(line string) (map[string]any, bool) {
	s := strings.TrimSpace(line)
	if s == "" || strings.Contains(s, "://") || strings.ContainsAny(s, " \t") {
		return nil, false
	}
	name := ""
	if hash := strings.IndexByte(s, '#'); hash >= 0 {
		name = strings.TrimSpace(s[hash+1:])
		if unesc, err := url.PathUnescape(name); err == nil {
			name = unesc
		}
		s = strings.TrimSpace(s[:hash])
	}

	proto := "socks5"
	lower := strings.ToLower(s)
	switch {
	case strings.HasPrefix(lower, "socks5:"):
		proto = "socks5"
		s = s[7:]
	case strings.HasPrefix(lower, "http:"):
		proto = "http"
		s = s[5:]
	case strings.HasPrefix(lower, "https:"):
		proto = "https"
		s = s[6:]
	}

	parts := strings.Split(s, ":")
	if len(parts) < 4 {
		return nil, false
	}
	host := strings.TrimSpace(parts[0])
	port, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if !looksLikeHost(host) || err != nil || port <= 0 || port > 65535 {
		return nil, false
	}
	user := parts[2]
	pass := strings.Join(parts[3:], ":")
	if user == "" || pass == "" {
		return nil, false
	}

	typ := proto
	tlsOn := false
	if proto == "https" {
		typ = "http"
		tlsOn = true
	}
	if name == "" {
		name = fmt.Sprintf("%s-%s:%d", strings.ToUpper(typ), host, port)
	}
	node := map[string]any{
		"name":     name,
		"type":     typ,
		"server":   host,
		"port":     port,
		"username": user,
		"password": pass,
	}
	if typ == "socks5" {
		node["udp"] = true
	}
	if tlsOn {
		node["tls"] = true
	}
	return node, true
}

func looksLikeHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	if !strings.Contains(host, ".") {
		return false
	}
	for _, r := range host {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

func looksLikeProxyHTTPURL(line string) bool {
	u, err := url.Parse(line)
	if err != nil {
		return false
	}
	if u.Hostname() == "" || u.Port() == "" {
		return false
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 || port > 65535 {
		return false
	}
	// Reject subscription URLs that have paths or non-proxy query parameters.
	if u.Path != "" && u.Path != "/" {
		return false
	}
	if u.RawQuery != "" {
		for k := range u.Query() {
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "insecure", "allowinsecure", "allow_insecure", "skip-cert-verify", "skip_cert_verify", "sni":
			default:
				return false
			}
		}
	}
	return true
}
