package subparser

import (
	"encoding/json"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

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
