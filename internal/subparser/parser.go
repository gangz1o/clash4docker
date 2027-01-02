package subparser

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ParsedNodeSummary is a lightweight summary of one parsed proxy node.
type ParsedNodeSummary struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	Server         string `json:"server"`
	Port           int    `json:"port"`
	SkipCertVerify bool   `json:"skipCertVerify,omitempty"`
}

// ParseResult holds the rendered Clash YAML along with structured node previews and line warnings.
type ParseResult struct {
	YAML      []byte
	Converted bool
	Count     int
	Nodes     []ParsedNodeSummary
	Warnings  []string
}

// ParseToClashYAML converts raw subscription text (either Clash YAML, base64-encoded
// proxy URI list, WireGuard INI blocks, or plain-text proxy URI lines) into valid Clash/Mihomo YAML bytes.
// If the input already looks like Clash YAML (contains proxies or proxy-providers), it
// is returned unmodified with converted=false.
func ParseToClashYAML(raw []byte) (out []byte, converted bool, count int, err error) {
	res, err := ParseDetailed(raw)
	if err != nil {
		return nil, false, 0, err
	}
	if !res.Converted {
		return res.YAML, false, 0, nil
	}
	return res.YAML, true, res.Count, nil
}

// ParseDetailed parses Clash YAML, Sing-box JSON, Base64 subscriptions, share URI lines,
// WireGuard INI blocks, or residential shorthand lines and returns normalized YAML plus node previews.
func ParseDetailed(raw []byte) (ParseResult, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return ParseResult{}, fmt.Errorf("输入内容为空")
	}

	// Fast check: if it parses as YAML mapping with proxies / proxy-providers, return as-is.
	if looksLikeClashYAML(trimmed) {
		nodes := ExtractProxySummaries(trimmed)
		return ParseResult{
			YAML:      raw,
			Converted: false,
			Count:     len(nodes),
			Nodes:     nodes,
		}, nil
	}

	// Sing-box JSON config (`{"outbounds": [...]}`) support.
	if bytes.HasPrefix(trimmed, []byte("{")) {
		if convertedYAML, cnt, ok := parseSingboxOutbounds(trimmed); ok {
			return ParseResult{
				YAML:      convertedYAML,
				Converted: true,
				Count:     cnt,
				Nodes:     ExtractProxySummaries(convertedYAML),
			}, nil
		}
	}

	text := string(trimmed)
	proxies, warnings := parsePlainTextNodes(text)
	if len(proxies) == 0 {
		if decoded, ok := decodeBase64Flexible(text); ok {
			decodedBytes := bytes.TrimSpace([]byte(decoded))
			// Support Base64-encoded Clash YAML subscriptions directly.
			if looksLikeClashYAML(decodedBytes) {
				nodes := ExtractProxySummaries(decodedBytes)
				return ParseResult{
					YAML:      decodedBytes,
					Converted: true,
					Count:     len(nodes),
					Nodes:     nodes,
				}, nil
			}
			// Support Base64-encoded Sing-box JSON subscriptions.
			if bytes.HasPrefix(decodedBytes, []byte("{")) {
				if convertedYAML, cnt, ok := parseSingboxOutbounds(decodedBytes); ok {
					return ParseResult{
						YAML:      convertedYAML,
						Converted: true,
						Count:     cnt,
						Nodes:     ExtractProxySummaries(convertedYAML),
					}, nil
				}
			}
			proxies, warnings = parsePlainTextNodes(decoded)
		}
	}

	if len(proxies) == 0 {
		if len(warnings) > 0 {
			return ParseResult{Warnings: warnings}, fmt.Errorf("未能解析出有效节点：%s", warnings[0])
		}
		return ParseResult{}, fmt.Errorf("未识别到有效的 Clash YAML、WireGuard 配置或节点链接（支持 vless/vmess/trojan/ss/hy2/tuic/wg/socks5/http）")
	}

	summaries := deduplicateProxyNames(proxies)
	payload := map[string]any{
		"proxies": proxies,
	}
	rendered, err := yaml.Marshal(payload)
	if err != nil {
		return ParseResult{}, fmt.Errorf("生成节点 YAML 失败: %w", err)
	}
	return ParseResult{
		YAML:      rendered,
		Converted: true,
		Count:     len(proxies),
		Nodes:     summaries,
		Warnings:  warnings,
	}, nil
}

// ParseSingleNode parses a single proxy share URI, WireGuard INI block, residential shorthand,
// or single-node YAML mapping into a Mihomo proxy map.
func ParseSingleNode(raw string) (map[string]any, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("节点内容不能为空")
	}
	// 1. WireGuard INI block
	if strings.Contains(strings.ToLower(trimmed), "[interface]") {
		nodes, warnings, _ := extractWireGuardBlocks(trimmed)
		if len(nodes) > 0 {
			return nodes[0], nil
		}
		if len(warnings) > 0 {
			return nil, fmt.Errorf("%s", warnings[0])
		}
		return nil, fmt.Errorf("WireGuard 配置不完整")
	}
	// 2. Share URI
	if strings.Contains(trimmed, "://") && !strings.Contains(trimmed, "\n") {
		p, err := ParseURI(trimmed)
		if err != nil {
			return nil, err
		}
		if p != nil {
			return p, nil
		}
	}
	// 3. Residential shorthand (ip:port:user:pass)
	if !strings.Contains(trimmed, "\n") {
		if p, ok := parseResidentialShorthand(trimmed); ok {
			return p, nil
		}
	}
	// 4. Single proxy YAML mapping (or Clash YAML with proxies:)
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(trimmed), &doc); err == nil && len(doc) > 0 {
		if _, hasType := doc["type"]; hasType {
			if _, hasServer := doc["server"]; hasServer {
				if strings.TrimSpace(strVal(doc["name"])) == "" {
					doc["name"] = fmt.Sprintf("%s-%s:%d", strings.ToUpper(strVal(doc["type"])), strVal(doc["server"]), intVal(doc["port"]))
				}
				return doc, nil
			}
		}
		if list, ok := doc["proxies"].([]any); ok && len(list) > 0 {
			if first, ok := list[0].(map[string]any); ok {
				return first, nil
			}
		}
	}
	// 5. Fallback to full ParseDetailed for base64 / sing-box / multi-line single node
	res, err := ParseDetailed([]byte(trimmed))
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(res.YAML, &parsed); err != nil || len(parsed.Proxies) == 0 {
		return nil, fmt.Errorf("未能识别出有效的单节点配置")
	}
	return parsed.Proxies[0], nil
}

// ExtractProxySummaries parses proxy summaries from a Clash/Mihomo YAML document.
// Uses lightweight top-level YAML slicing to skip megabytes of unrelated `rules:` sections.
func ExtractProxySummaries(clashYAML []byte) []ParsedNodeSummary {
	target := clashYAML
	if sliced, ok := extractTopLevelYAMLSection(clashYAML, "proxies"); ok {
		if len(sliced) == 0 {
			return nil
		}
		target = sliced
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(target, &doc); err != nil || len(doc.Content) == 0 {
		return nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil
	}
	var proxiesNode *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "proxies" {
			proxiesNode = root.Content[i+1]
			break
		}
	}
	if proxiesNode == nil || proxiesNode.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]ParsedNodeSummary, 0, len(proxiesNode.Content))
	for _, item := range proxiesNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		var s ParsedNodeSummary
		for i := 0; i+1 < len(item.Content); i += 2 {
			k := item.Content[i].Value
			v := item.Content[i+1]
			if v.Kind != yaml.ScalarNode {
				continue
			}
			switch k {
			case "name":
				s.Name = strings.TrimSpace(v.Value)
			case "type":
				s.Type = strings.TrimSpace(v.Value)
			case "server":
				s.Server = strings.TrimSpace(v.Value)
			case "port":
				s.Port, _ = strconv.Atoi(strings.TrimSpace(v.Value))
			case "skip-cert-verify":
				s.SkipCertVerify = strings.EqualFold(strings.TrimSpace(v.Value), "true")
			}
		}
		if s.Name != "" {
			out = append(out, s)
		}
	}
	return out
}

// extractTopLevelYAMLSection slices only the requested top-level key blocks from a YAML document,
// avoiding full AST allocation for massive `rules:` blocks on memory-constrained routers/NAS devices.
// Returns (nil, false) to safely fall back to full parsing when anchors, merge keys, or flow roots appear.
func extractTopLevelYAMLSection(raw []byte, keys ...string) ([]byte, bool) {
	cleaned := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimSpace(cleaned)
	if len(trimmed) == 0 || len(keys) == 0 {
		return nil, false
	}
	if trimmed[0] == '{' || trimmed[0] == '[' ||
		bytes.Contains(cleaned, []byte("<<:")) ||
		bytes.Contains(cleaned, []byte(" &")) ||
		bytes.Contains(cleaned, []byte(":&")) {
		return nil, false
	}
	want := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		want[k] = struct{}{}
	}
	var out bytes.Buffer
	capturing := false
	seenDocStart := false
	pos := 0
	n := len(cleaned)
	for pos < n {
		nl := bytes.IndexByte(cleaned[pos:], '\n')
		var line []byte
		if nl < 0 {
			line = cleaned[pos:]
			pos = n
		} else {
			line = cleaned[pos : pos+nl+1]
			pos += nl + 1
		}
		body := bytes.TrimRight(line, "\r\n")
		if len(body) == 0 {
			if capturing {
				out.Write(line)
			}
			continue
		}
		first := body[0]
		if first == '#' {
			continue
		}
		if first == ' ' || first == '\t' {
			if capturing {
				out.Write(line)
			}
			continue
		}
		if bytes.Equal(bytes.TrimSpace(body), []byte("---")) {
			if seenDocStart {
				return nil, false
			}
			seenDocStart = true
			continue
		}
		if bytes.Equal(bytes.TrimSpace(body), []byte("...")) {
			break
		}
		colon := bytes.IndexByte(body, ':')
		if colon <= 0 {
			return nil, false
		}
		key := strings.TrimSpace(string(body[:colon]))
		key = strings.Trim(key, `"'`)
		if _, match := want[key]; match {
			capturing = true
			out.Write(line)
		} else {
			capturing = false
		}
	}
	return out.Bytes(), true
}

func parsePlainTextNodes(text string) ([]map[string]any, []string) {
	wgNodes, warnings, rest := extractWireGuardBlocks(text)
	proxies := make([]map[string]any, 0, len(wgNodes)+8)
	proxies = append(proxies, wgNodes...)

	for idx, rawLine := range strings.Split(strings.ReplaceAll(rest, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		lower := strings.ToLower(line)
		isKnownScheme := false
		for _, prefix := range []string{
			"ss://", "vmess://", "vless://", "trojan://",
			"hysteria2://", "hy2://", "tuic://",
			"socks5://", "socks://", "wireguard://", "wg://",
		} {
			if strings.HasPrefix(lower, prefix) {
				isKnownScheme = true
				break
			}
		}
		if isKnownScheme {
			p, err := ParseURI(line)
			if err != nil || p == nil {
				warnings = append(warnings, fmt.Sprintf("第 %d 行解析失败: %v", idx+1, err))
				continue
			}
			proxies = append(proxies, p)
			continue
		}
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
			if looksLikeProxyHTTPURL(line) {
				p, err := ParseURI(line)
				if err != nil || p == nil {
					warnings = append(warnings, fmt.Sprintf("第 %d 行 HTTP 代理解析失败: %v", idx+1, err))
					continue
				}
				proxies = append(proxies, p)
			}
			continue
		}
		if p, ok := parseResidentialShorthand(line); ok {
			proxies = append(proxies, p)
		}
	}
	return proxies, warnings
}

func deduplicateProxyNames(proxies []map[string]any) []ParsedNodeSummary {
	usedNames := map[string]int{}
	summaries := make([]ParsedNodeSummary, 0, len(proxies))
	for _, p := range proxies {
		baseName, _ := p["name"].(string)
		baseName = strings.TrimSpace(baseName)
		if baseName == "" {
			baseName = fmt.Sprintf("%s-%v", p["type"], p["server"])
		}
		uniqueName := baseName
		if n := usedNames[baseName]; n > 0 {
			uniqueName = fmt.Sprintf("%s #%d", baseName, n+1)
		}
		usedNames[baseName]++
		p["name"] = uniqueName
		summaries = append(summaries, ParsedNodeSummary{
			Name:           uniqueName,
			Type:           strVal(p["type"]),
			Server:         strVal(p["server"]),
			Port:           intVal(p["port"]),
			SkipCertVerify: boolVal(p["skip-cert-verify"]),
		})
	}
	return summaries
}

// ParseURI parses a single share URI into a Mihomo proxy map.
func ParseURI(raw string) (map[string]any, error) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return nil, nil
	}
	lower := strings.ToLower(line)
	switch {
	case strings.HasPrefix(lower, "ss://"):
		return parseSS(line)
	case strings.HasPrefix(lower, "vmess://"):
		return parseVMess(line)
	case strings.HasPrefix(lower, "vless://"):
		return parseVLESS(line)
	case strings.HasPrefix(lower, "trojan://"):
		return parseTrojan(line)
	case strings.HasPrefix(lower, "hysteria2://"), strings.HasPrefix(lower, "hy2://"):
		return parseHysteria2(line)
	case strings.HasPrefix(lower, "tuic://"):
		return parseTUIC(line)
	case strings.HasPrefix(lower, "wireguard://"), strings.HasPrefix(lower, "wg://"):
		return parseWireGuardURI(line)
	case strings.HasPrefix(lower, "socks5://"), strings.HasPrefix(lower, "socks://"):
		return parseSocksOrHTTP(line, "socks5")
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return parseSocksOrHTTP(line, "http")
	default:
		return nil, fmt.Errorf("unsupported scheme")
	}
}

func parseSS(line string) (map[string]any, error) {
	rest := line[5:]
	name := ""
	if idx := strings.IndexByte(rest, '#'); idx >= 0 {
		if unesc, err := url.PathUnescape(rest[idx+1:]); err == nil {
			name = unesc
		} else {
			name = rest[idx+1:]
		}
		rest = rest[:idx]
	}
	var queryParams url.Values
	if qIdx := strings.IndexByte(rest, '?'); qIdx >= 0 {
		queryParams, _ = url.ParseQuery(rest[qIdx+1:])
		rest = rest[:qIdx]
	}

	var cipher, password, server string
	var port int

	if at := strings.LastIndexByte(rest, '@'); at >= 0 {
		userPart := rest[:at]
		hostPort := strings.TrimRight(rest[at+1:], "/")
		if decoded, ok := decodeBase64Flexible(userPart); ok && strings.Contains(decoded, ":") {
			userPart = decoded
		} else if unesc, err := url.PathUnescape(userPart); err == nil {
			userPart = unesc
		}
		c, p, ok := strings.Cut(userPart, ":")
		if !ok {
			return nil, fmt.Errorf("invalid ss userinfo")
		}
		cipher, password = c, p
		var err error
		server, port, err = splitHostPort(hostPort)
		if err != nil {
			return nil, err
		}
	} else {
		decoded, ok := decodeBase64Flexible(rest)
		if !ok {
			return nil, fmt.Errorf("invalid legacy ss base64")
		}
		at := strings.LastIndexByte(decoded, '@')
		if at < 0 {
			return nil, fmt.Errorf("invalid legacy ss format")
		}
		c, p, ok := strings.Cut(decoded[:at], ":")
		if !ok {
			return nil, fmt.Errorf("invalid legacy ss credentials")
		}
		cipher, password = c, p
		var err error
		server, port, err = splitHostPort(decoded[at+1:])
		if err != nil {
			return nil, err
		}
	}

	if name == "" {
		name = fmt.Sprintf("SS-%s:%d", server, port)
	}
	node := map[string]any{
		"name":     name,
		"type":     "ss",
		"server":   server,
		"port":     port,
		"cipher":   cipher,
		"password": password,
		"udp":      true,
	}
	if queryParams != nil {
		if rawPlugin := strings.TrimSpace(queryParams.Get("plugin")); rawPlugin != "" {
			applySSPlugin(node, rawPlugin)
		}
	}
	return node, nil
}

func applySSPlugin(node map[string]any, rawPlugin string) {
	parts := strings.Split(rawPlugin, ";")
	if len(parts) == 0 {
		return
	}
	pluginName := strings.TrimSpace(parts[0])
	if pluginName == "" {
		return
	}
	opts := map[string]any{}
	for _, seg := range parts[1:] {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		k, v, hasEq := strings.Cut(seg, "=")
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if !hasEq {
			opts[k] = true
			continue
		}
		opts[k] = v
	}

	lower := strings.ToLower(pluginName)
	switch {
	case lower == "obfs-local" || lower == "simple-obfs" || lower == "obfs":
		node["plugin"] = "obfs"
		pOpts := map[string]any{}
		if m, ok := opts["obfs"]; ok {
			pOpts["mode"] = m
		} else if m, ok := opts["mode"]; ok {
			pOpts["mode"] = m
		}
		if h, ok := opts["obfs-host"]; ok {
			pOpts["host"] = h
		} else if h, ok := opts["host"]; ok {
			pOpts["host"] = h
		}
		if len(pOpts) > 0 {
			node["plugin-opts"] = pOpts
		}
	case lower == "v2ray-plugin":
		node["plugin"] = "v2ray-plugin"
		pOpts := map[string]any{}
		if m, ok := opts["mode"]; ok {
			pOpts["mode"] = m
		} else {
			pOpts["mode"] = "websocket"
		}
		if _, ok := opts["tls"]; ok {
			pOpts["tls"] = true
		}
		if h, ok := opts["host"]; ok {
			pOpts["host"] = h
		}
		if p, ok := opts["path"]; ok {
			pOpts["path"] = p
		}
		if _, ok := opts["mux"]; ok {
			pOpts["mux"] = opts["mux"] == true || opts["mux"] == "true" || opts["mux"] == "1"
		}
		node["plugin-opts"] = pOpts
	case lower == "shadow-tls":
		node["plugin"] = "shadow-tls"
		pOpts := map[string]any{}
		for k, v := range opts {
			switch k {
			case "host", "password", "version":
				if k == "version" {
					if iv, err := strconv.Atoi(fmt.Sprintf("%v", v)); err == nil {
						pOpts[k] = iv
						continue
					}
				}
				pOpts[k] = v
			}
		}
		if len(pOpts) > 0 {
			node["plugin-opts"] = pOpts
		}
	default:
		node["plugin"] = pluginName
		if len(opts) > 0 {
			node["plugin-opts"] = opts
		}
	}
}

func parseVMess(line string) (map[string]any, error) {
	decoded, ok := decodeBase64Flexible(strings.TrimSpace(line[8:]))
	if !ok {
		return nil, fmt.Errorf("invalid vmess base64")
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(decoded), &raw); err != nil {
		return nil, err
	}
	server := strings.TrimSpace(strVal(raw["add"]))
	port := intVal(raw["port"])
	uuid := strings.TrimSpace(strVal(raw["id"]))
	if server == "" || port <= 0 || uuid == "" {
		return nil, fmt.Errorf("incomplete vmess node")
	}
	name := strings.TrimSpace(strVal(raw["ps"]))
	if name == "" {
		name = fmt.Sprintf("VMess-%s:%d", server, port)
	}
	cipher := strings.TrimSpace(strVal(raw["scy"]))
	if cipher == "" {
		cipher = "auto"
	}
	node := map[string]any{
		"name":    name,
		"type":    "vmess",
		"server":  server,
		"port":    port,
		"uuid":    uuid,
		"alterId": intVal(raw["aid"]),
		"cipher":  cipher,
		"udp":     true,
	}
	if strings.EqualFold(strVal(raw["tls"]), "tls") {
		node["tls"] = true
		if sni := firstNonEmpty(strVal(raw["sni"]), strVal(raw["host"])); sni != "" {
			node["servername"] = sni
		}
		if fp := strVal(raw["fp"]); fp != "" {
			node["client-fingerprint"] = fp
		}
		if boolVal(raw["skip-cert-verify"]) || boolVal(raw["allowInsecure"]) || boolVal(raw["allow_insecure"]) || boolVal(raw["insecure"]) {
			node["skip-cert-verify"] = true
		}
	}
	netType := strings.ToLower(strings.TrimSpace(strVal(raw["net"])))
	switch netType {
	case "ws":
		node["network"] = "ws"
		wsOpts := map[string]any{}
		if p := strVal(raw["path"]); p != "" {
			wsOpts["path"] = p
		}
		if h := strVal(raw["host"]); h != "" {
			wsOpts["headers"] = map[string]any{"Host": h}
		}
		if len(wsOpts) > 0 {
			node["ws-opts"] = wsOpts
		}
	case "grpc":
		node["network"] = "grpc"
		if sn := strVal(raw["path"]); sn != "" {
			node["grpc-opts"] = map[string]any{"grpc-service-name": sn}
		}
	}
	return node, nil
}

func parseVLESS(line string) (map[string]any, error) {
	u, err := url.Parse(line)
	if err != nil {
		return nil, err
	}
	server := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if server == "" || err != nil || port <= 0 {
		return nil, fmt.Errorf("invalid vless host/port")
	}
	uuid := u.User.Username()
	if uuid == "" {
		return nil, fmt.Errorf("missing vless uuid")
	}
	q := u.Query()
	name := strings.TrimSpace(u.Fragment)
	if name == "" {
		name = fmt.Sprintf("VLESS-%s:%d", server, port)
	}
	node := map[string]any{
		"name":   name,
		"type":   "vless",
		"server": server,
		"port":   port,
		"uuid":   uuid,
		"udp":    true,
	}
	if flow := q.Get("flow"); flow != "" {
		node["flow"] = flow
	}
	if pe := q.Get("packetEncoding"); pe != "" {
		node["packet-encoding"] = pe
	}
	sec := strings.ToLower(q.Get("security"))
	if sec == "tls" || sec == "reality" {
		node["tls"] = true
		if sni := firstNonEmpty(q.Get("sni"), q.Get("servername"), q.Get("host")); sni != "" {
			node["servername"] = sni
		}
		if fp := q.Get("fp"); fp != "" {
			node["client-fingerprint"] = fp
		}
		if alpn := parseCSVList(q.Get("alpn")); len(alpn) > 0 {
			node["alpn"] = alpn
		}
		if isQueryInsecure(q) {
			node["skip-cert-verify"] = true
		}
		if sec == "reality" {
			reality := map[string]any{}
			if pbk := q.Get("pbk"); pbk != "" {
				reality["public-key"] = pbk
			}
			if sid := q.Get("sid"); sid != "" {
				reality["short-id"] = sid
			}
			if len(reality) > 0 {
				node["reality-opts"] = reality
			}
		}
	}
	applyTransportQuery(node, q)
	return node, nil
}

func parseTrojan(line string) (map[string]any, error) {
	u, err := url.Parse(line)
	if err != nil {
		return nil, err
	}
	server := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if server == "" || err != nil || port <= 0 {
		return nil, fmt.Errorf("invalid trojan host/port")
	}
	password := u.User.Username()
	if password == "" {
		return nil, fmt.Errorf("missing trojan password")
	}
	q := u.Query()
	name := strings.TrimSpace(u.Fragment)
	if name == "" {
		name = fmt.Sprintf("Trojan-%s:%d", server, port)
	}
	node := map[string]any{
		"name":     name,
		"type":     "trojan",
		"server":   server,
		"port":     port,
		"password": password,
		"udp":      true,
	}
	if sni := firstNonEmpty(q.Get("sni"), q.Get("peer"), q.Get("host")); sni != "" {
		node["sni"] = sni
	}
	if isQueryInsecure(q) {
		node["skip-cert-verify"] = true
	}
	if fp := q.Get("fp"); fp != "" {
		node["client-fingerprint"] = fp
	}
	applyTransportQuery(node, q)
	return node, nil
}

func parseHysteria2(line string) (map[string]any, error) {
	normalized := line
	if strings.HasPrefix(strings.ToLower(normalized), "hy2://") {
		normalized = "hysteria2://" + normalized[6:]
	}
	u, err := url.Parse(normalized)
	if err != nil {
		return nil, err
	}
	server := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if server == "" || err != nil || port <= 0 {
		return nil, fmt.Errorf("invalid hysteria2 host/port")
	}
	password := u.User.Username()
	if p, hasPass := u.User.Password(); hasPass && p != "" {
		password = password + ":" + p
	}
	q := u.Query()
	name := strings.TrimSpace(u.Fragment)
	if name == "" {
		name = fmt.Sprintf("Hy2-%s:%d", server, port)
	}
	node := map[string]any{
		"name":     name,
		"type":     "hysteria2",
		"server":   server,
		"port":     port,
		"password": password,
	}
	if sni := q.Get("sni"); sni != "" {
		node["sni"] = sni
	}
	if mport := strings.TrimSpace(q.Get("mport")); mport != "" {
		node["ports"] = mport
	}
	if alpn := parseCSVList(q.Get("alpn")); len(alpn) > 0 {
		node["alpn"] = alpn
	}
	if pin := strings.TrimSpace(firstNonEmpty(q.Get("pinSHA256"), q.Get("pinsha256"))); pin != "" {
		node["fingerprint"] = pin
	}
	if isQueryInsecure(q) {
		node["skip-cert-verify"] = true
	}
	if obfs := q.Get("obfs"); obfs != "" {
		node["obfs"] = obfs
		if obfsPass := q.Get("obfs-password"); obfsPass != "" {
			node["obfs-password"] = obfsPass
		}
	}
	return node, nil
}

func parseTUIC(line string) (map[string]any, error) {
	u, err := url.Parse(line)
	if err != nil {
		return nil, err
	}
	server := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if server == "" || err != nil || port <= 0 {
		return nil, fmt.Errorf("invalid tuic host/port")
	}
	uuid := u.User.Username()
	password, _ := u.User.Password()
	q := u.Query()
	name := strings.TrimSpace(u.Fragment)
	if name == "" {
		name = fmt.Sprintf("TUIC-%s:%d", server, port)
	}
	node := map[string]any{
		"name":     name,
		"type":     "tuic",
		"server":   server,
		"port":     port,
		"uuid":     uuid,
		"password": password,
		"udp":      true,
	}
	if sni := q.Get("sni"); sni != "" {
		node["sni"] = sni
	}
	if cc := q.Get("congestion_control"); cc != "" {
		node["congestion-controller"] = cc
	}
	if isQueryInsecure(q) {
		node["skip-cert-verify"] = true
	}
	return node, nil
}

func parseSocksOrHTTP(line, typ string) (map[string]any, error) {
	u, err := url.Parse(line)
	if err != nil {
		return nil, err
	}
	server := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if server == "" || err != nil || port <= 0 {
		return nil, fmt.Errorf("invalid %s host/port", typ)
	}
	name := strings.TrimSpace(u.Fragment)
	if name == "" {
		name = fmt.Sprintf("%s-%s:%d", strings.ToUpper(typ), server, port)
	}
	node := map[string]any{
		"name":   name,
		"type":   typ,
		"server": server,
		"port":   port,
	}
	if u.User != nil {
		if user := u.User.Username(); user != "" {
			node["username"] = user
		}
		if pass, ok := u.User.Password(); ok && pass != "" {
			node["password"] = pass
		}
	}
	if typ == "socks5" {
		node["udp"] = true
	}
	if strings.EqualFold(u.Scheme, "https") {
		node["tls"] = true
	}
	if q := u.Query(); isQueryInsecure(q) {
		node["skip-cert-verify"] = true
	}
	return node, nil
}

func applyTransportQuery(node map[string]any, q url.Values) {
	netType := strings.ToLower(q.Get("type"))
	switch netType {
	case "ws", "httpupgrade":
		node["network"] = "ws"
		wsOpts := map[string]any{}
		if netType == "httpupgrade" {
			wsOpts["v2ray-http-upgrade"] = true
		}
		if p := q.Get("path"); p != "" {
			cleanPath, ed := extractWSEarlyData(p)
			wsOpts["path"] = cleanPath
			if ed > 0 {
				wsOpts["max-early-data"] = ed
				wsOpts["early-data-header-name"] = "Sec-WebSocket-Protocol"
			}
		}
		if edStr := strings.TrimSpace(q.Get("ed")); edStr != "" {
			if ed, err := strconv.Atoi(edStr); err == nil && ed > 0 {
				wsOpts["max-early-data"] = ed
				wsOpts["early-data-header-name"] = "Sec-WebSocket-Protocol"
			}
		}
		if h := q.Get("host"); h != "" {
			wsOpts["headers"] = map[string]any{"Host": h}
		}
		if len(wsOpts) > 0 {
			node["ws-opts"] = wsOpts
		}
	case "xhttp", "splithttp":
		node["network"] = "xhttp"
		xOpts := map[string]any{}
		if p := q.Get("path"); p != "" {
			xOpts["path"] = p
		}
		if h := q.Get("host"); h != "" {
			xOpts["host"] = h
		}
		if m := q.Get("mode"); m != "" {
			xOpts["mode"] = m
		}
		if len(xOpts) > 0 {
			node["xhttp-opts"] = xOpts
		}
	case "grpc":
		node["network"] = "grpc"
		if sn := firstNonEmpty(q.Get("serviceName"), q.Get("path")); sn != "" {
			node["grpc-opts"] = map[string]any{"grpc-service-name": sn}
		}
	case "h2", "http":
		node["network"] = "h2"
		h2Opts := map[string]any{}
		if p := q.Get("path"); p != "" {
			h2Opts["path"] = p
		}
		if h := q.Get("host"); h != "" {
			h2Opts["host"] = []string{h}
		}
		if len(h2Opts) > 0 {
			node["h2-opts"] = h2Opts
		}
	}
}

func extractWSEarlyData(rawPath string) (string, int) {
	if idx := strings.Index(rawPath, "?ed="); idx >= 0 {
		edPart := rawPath[idx+4:]
		if amp := strings.IndexByte(edPart, '&'); amp >= 0 {
			edPart = edPart[:amp]
		}
		if ed, err := strconv.Atoi(strings.TrimSpace(edPart)); err == nil && ed > 0 {
			return rawPath[:idx], ed
		}
	}
	return rawPath, 0
}

func parseCSVList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	out := make([]string, 0)
	for _, s := range strings.Split(raw, ",") {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func looksLikeClashYAML(raw []byte) bool {
	target := raw
	if sliced, ok := extractTopLevelYAMLSection(raw, "proxies", "proxy-providers"); ok {
		if len(bytes.TrimSpace(sliced)) == 0 {
			return false
		}
		target = sliced
	}
	var doc yaml.Node
	if yamlErr := yaml.Unmarshal(target, &doc); yamlErr == nil && len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
		root := doc.Content[0]
		for i := 0; i+1 < len(root.Content); i += 2 {
			k := root.Content[i].Value
			if k == "proxies" || k == "proxy-providers" {
				return true
			}
		}
	}
	return false
}

func splitHostPort(raw string) (string, int, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "[") {
		end := strings.IndexByte(raw, ']')
		if end < 0 || end+2 > len(raw) || raw[end+1] != ':' {
			return "", 0, fmt.Errorf("invalid ipv6 host:port")
		}
		port, err := strconv.Atoi(raw[end+2:])
		if err != nil || port <= 0 || port > 65535 {
			return "", 0, fmt.Errorf("invalid port")
		}
		return raw[1:end], port, nil
	}
	colon := strings.LastIndexByte(raw, ':')
	if colon <= 0 {
		return "", 0, fmt.Errorf("missing port")
	}
	port, err := strconv.Atoi(raw[colon+1:])
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, fmt.Errorf("invalid port")
	}
	return raw[:colon], port, nil
}

func decodeBase64Flexible(raw string) (string, bool) {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, raw)
	if len(cleaned) < 8 {
		return "", false
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(cleaned); err == nil && len(b) > 0 {
			return string(b), true
		}
	}
	return "", false
}

func strVal(v any) string {
	if v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return s
	case float64:
		return strconv.FormatInt(int64(s), 10)
	case int:
		return strconv.Itoa(s)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func intVal(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(n))
		return i
	default:
		return 0
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func boolVal(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case int:
		return b != 0
	case float64:
		return b != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(b))
		return s == "true" || s == "1" || s == "yes"
	default:
		return false
	}
}

func isQueryInsecure(q url.Values) bool {
	for k, vals := range q {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "insecure", "allowinsecure", "allow_insecure", "skip-cert-verify", "skip_cert_verify":
			for _, v := range vals {
				s := strings.ToLower(strings.TrimSpace(v))
				if s == "1" || s == "true" || s == "yes" {
					return true
				}
			}
		}
	}
	return false
}
