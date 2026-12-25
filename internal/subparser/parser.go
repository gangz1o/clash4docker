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

// ParseToClashYAML converts raw subscription text (either Clash YAML, base64-encoded
// proxy URI list, or plain-text proxy URI lines) into valid Clash/Mihomo YAML bytes.
// If the input already looks like Clash YAML (contains proxies or proxy-providers), it
// is returned unmodified with converted=false.
func ParseToClashYAML(raw []byte) (out []byte, converted bool, count int, err error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil, false, 0, fmt.Errorf("输入内容为空")
	}

	// Fast check: if it parses as YAML mapping with proxies / proxy-providers, return as-is.
	if looksLikeClashYAML(trimmed) {
		return raw, false, 0, nil
	}

	// Sing-box JSON config (`{"outbounds": [...]}`) support.
	if bytes.HasPrefix(trimmed, []byte("{")) {
		if convertedYAML, cnt, ok := parseSingboxOutbounds(trimmed); ok {
			return convertedYAML, true, cnt, nil
		}
	}

	text := string(trimmed)
	lines := extractProxyLines(text)
	if len(lines) == 0 {
		if decoded, ok := decodeBase64Flexible(text); ok {
			decodedBytes := bytes.TrimSpace([]byte(decoded))
			// Support Base64-encoded Clash YAML subscriptions directly.
			if looksLikeClashYAML(decodedBytes) {
				return decodedBytes, true, 0, nil
			}
			// Support Base64-encoded Sing-box JSON subscriptions.
			if bytes.HasPrefix(decodedBytes, []byte("{")) {
				if convertedYAML, cnt, ok := parseSingboxOutbounds(decodedBytes); ok {
					return convertedYAML, true, cnt, nil
				}
			}
			lines = extractProxyLines(decoded)
		}
	}
	if len(lines) == 0 {
		return nil, false, 0, fmt.Errorf("未识别到有效的 Clash YAML、Sing-box JSON 或节点分享链接（支持 vless/vmess/trojan/ss/hy2/tuic/socks5/http）")
	}

	proxies := make([]map[string]any, 0, len(lines))
	usedNames := map[string]int{}
	for _, line := range lines {
		p, parseErr := ParseURI(line)
		if parseErr != nil || p == nil {
			continue
		}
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
		proxies = append(proxies, p)
	}

	if len(proxies) == 0 {
		return nil, false, 0, fmt.Errorf("未能从分享链接中解析出任何有效节点")
	}

	payload := map[string]any{
		"proxies": proxies,
	}
	rendered, err := yaml.Marshal(payload)
	if err != nil {
		return nil, false, 0, fmt.Errorf("生成节点 YAML 失败: %w", err)
	}
	return rendered, true, len(proxies), nil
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
	case strings.HasPrefix(lower, "socks5://"), strings.HasPrefix(lower, "socks://"):
		return parseSocksOrHTTP(line, "socks5")
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return parseSocksOrHTTP(line, "http")
	default:
		return nil, fmt.Errorf("unsupported scheme")
	}
}

func extractProxyLines(text string) []string {
	var out []string
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		for _, prefix := range []string{"ss://", "vmess://", "vless://", "trojan://", "hysteria2://", "hy2://", "tuic://", "socks5://", "socks://"} {
			if strings.HasPrefix(lower, prefix) {
				out = append(out, line)
				break
			}
		}
	}
	return out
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
		if q.Get("allowInsecure") == "1" || strings.EqualFold(q.Get("allowInsecure"), "true") {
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
	if q.Get("allowInsecure") == "1" || strings.EqualFold(q.Get("allowInsecure"), "true") {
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
	if q.Get("insecure") == "1" || strings.EqualFold(q.Get("insecure"), "true") {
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
	if q.Get("allow_insecure") == "1" {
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
	var doc yaml.Node
	if yamlErr := yaml.Unmarshal(raw, &doc); yamlErr == nil && len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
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

// parseSingboxOutbounds converts a Sing-box JSON configuration (`{"outbounds": [...]}`) into Clash/Mihomo YAML.
func parseSingboxOutbounds(raw []byte) ([]byte, int, bool) {
	var cfg struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil || len(cfg.Outbounds) == 0 {
		return nil, 0, false
	}
	proxies := make([]map[string]any, 0, len(cfg.Outbounds))
	usedNames := map[string]int{}
	for _, ob := range cfg.Outbounds {
		p := convertSingboxOutbound(ob)
		if p == nil {
			continue
		}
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
		proxies = append(proxies, p)
	}
	if len(proxies) == 0 {
		return nil, 0, false
	}
	rendered, err := yaml.Marshal(map[string]any{"proxies": proxies})
	if err != nil {
		return nil, 0, false
	}
	return rendered, len(proxies), true
}

func convertSingboxOutbound(ob map[string]any) map[string]any {
	typ := strings.ToLower(strings.TrimSpace(strVal(ob["type"])))
	server := strings.TrimSpace(strVal(ob["server"]))
	port := intVal(ob["server_port"])
	tag := strings.TrimSpace(strVal(ob["tag"]))
	if server == "" || port <= 0 {
		return nil
	}

	var node map[string]any
	switch typ {
	case "shadowsocks":
		node = map[string]any{
			"name":     tag,
			"type":     "ss",
			"server":   server,
			"port":     port,
			"cipher":   strVal(ob["method"]),
			"password": strVal(ob["password"]),
			"udp":      true,
		}
		if plugin := strVal(ob["plugin"]); plugin != "" {
			raw := plugin
			if opts := strVal(ob["plugin_opts"]); opts != "" {
				raw += ";" + opts
			}
			applySSPlugin(node, raw)
		}
	case "vmess":
		cipher := strVal(ob["security"])
		if cipher == "" {
			cipher = "auto"
		}
		node = map[string]any{
			"name":    tag,
			"type":    "vmess",
			"server":  server,
			"port":    port,
			"uuid":    strVal(ob["uuid"]),
			"alterId": intVal(ob["alter_id"]),
			"cipher":  cipher,
			"udp":     true,
		}
	case "vless":
		node = map[string]any{
			"name":   tag,
			"type":   "vless",
			"server": server,
			"port":   port,
			"uuid":   strVal(ob["uuid"]),
			"udp":    true,
		}
		if flow := strVal(ob["flow"]); flow != "" {
			node["flow"] = flow
		}
	case "trojan":
		node = map[string]any{
			"name":     tag,
			"type":     "trojan",
			"server":   server,
			"port":     port,
			"password": strVal(ob["password"]),
			"udp":      true,
		}
	case "hysteria2":
		node = map[string]any{
			"name":     tag,
			"type":     "hysteria2",
			"server":   server,
			"port":     port,
			"password": strVal(ob["password"]),
		}
		if obfsMap, ok := ob["obfs"].(map[string]any); ok {
			if ot := strVal(obfsMap["type"]); ot != "" {
				node["obfs"] = ot
			}
			if op := strVal(obfsMap["password"]); op != "" {
				node["obfs-password"] = op
			}
		}
	case "tuic":
		node = map[string]any{
			"name":     tag,
			"type":     "tuic",
			"server":   server,
			"port":     port,
			"uuid":     strVal(ob["uuid"]),
			"password": strVal(ob["password"]),
			"udp":      true,
		}
		if cc := strVal(ob["congestion_control"]); cc != "" {
			node["congestion-controller"] = cc
		}
	case "socks":
		node = map[string]any{
			"name":   tag,
			"type":   "socks5",
			"server": server,
			"port":   port,
			"udp":    true,
		}
		if u := strVal(ob["username"]); u != "" {
			node["username"] = u
		}
		if p := strVal(ob["password"]); p != "" {
			node["password"] = p
		}
	case "http":
		node = map[string]any{
			"name":   tag,
			"type":   "http",
			"server": server,
			"port":   port,
		}
		if u := strVal(ob["username"]); u != "" {
			node["username"] = u
		}
		if p := strVal(ob["password"]); p != "" {
			node["password"] = p
		}
	default:
		return nil
	}

	if tlsMap, ok := ob["tls"].(map[string]any); ok {
		if enabled, _ := tlsMap["enabled"].(bool); enabled {
			if typ == "vmess" || typ == "vless" || typ == "http" {
				node["tls"] = true
			}
			if sni := strVal(tlsMap["server_name"]); sni != "" {
				if typ == "trojan" || typ == "hysteria2" || typ == "tuic" {
					node["sni"] = sni
				} else {
					node["servername"] = sni
				}
			}
			if insec, _ := tlsMap["insecure"].(bool); insec {
				node["skip-cert-verify"] = true
			}
			if utls, ok := tlsMap["utls"].(map[string]any); ok {
				if fp := strVal(utls["fingerprint"]); fp != "" {
					node["client-fingerprint"] = fp
				}
			}
			if reality, ok := tlsMap["reality"].(map[string]any); ok {
				if ren, _ := reality["enabled"].(bool); ren {
					ro := map[string]any{}
					if pbk := strVal(reality["public_key"]); pbk != "" {
						ro["public-key"] = pbk
					}
					if sid := strVal(reality["short_id"]); sid != "" {
						ro["short-id"] = sid
					}
					if len(ro) > 0 {
						node["reality-opts"] = ro
					}
				}
			}
		}
	}

	if trMap, ok := ob["transport"].(map[string]any); ok {
		switch strings.ToLower(strVal(trMap["type"])) {
		case "ws", "httpupgrade":
			node["network"] = "ws"
			wsOpts := map[string]any{}
			if strings.EqualFold(strVal(trMap["type"]), "httpupgrade") {
				wsOpts["v2ray-http-upgrade"] = true
			}
			if p := strVal(trMap["path"]); p != "" {
				wsOpts["path"] = p
			}
			if hdrs, ok := trMap["headers"].(map[string]any); ok && len(hdrs) > 0 {
				wsOpts["headers"] = hdrs
			}
			if ed := intVal(trMap["max_early_data"]); ed > 0 {
				wsOpts["max-early-data"] = ed
				if hdr := strVal(trMap["early_data_header_name"]); hdr != "" {
					wsOpts["early-data-header-name"] = hdr
				}
			}
			if len(wsOpts) > 0 {
				node["ws-opts"] = wsOpts
			}
		case "grpc":
			node["network"] = "grpc"
			if sn := strVal(trMap["service_name"]); sn != "" {
				node["grpc-opts"] = map[string]any{"grpc-service-name": sn}
			}
		case "http":
			node["network"] = "h2"
			h2Opts := map[string]any{}
			if p := strVal(trMap["path"]); p != "" {
				h2Opts["path"] = p
			}
			if hosts, ok := trMap["host"].([]any); ok && len(hosts) > 0 {
				hList := make([]string, 0, len(hosts))
				for _, h := range hosts {
					if hs := strVal(h); hs != "" {
						hList = append(hList, hs)
					}
				}
				if len(hList) > 0 {
					h2Opts["host"] = hList
				}
			}
			if len(h2Opts) > 0 {
				node["h2-opts"] = h2Opts
			}
		}
	}
	return node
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
