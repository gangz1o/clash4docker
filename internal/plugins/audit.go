package plugins

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// auditedCompileConfig decodes ONLY the 5 security-audited top-level keys from a compiled
// Mihomo JSON document, skipping large unrelated sections (rules, rule-providers, proxy-groups)
// to eliminate peak heap amplification during plugin compilation.
type auditedCompileConfig struct {
	ExternalController any             `json:"external-controller"`
	Secret             any             `json:"secret"`
	Authentication     any             `json:"authentication"`
	Proxies            json.RawMessage `json:"proxies"`
	ProxyProviders     json.RawMessage `json:"proxy-providers"`
}

type auditedProxyItem struct {
	Type   string `json:"type"`
	Server string `json:"server"`
	Port   any    `json:"port"`
}

// AuditCompileMutation inspects before/after compiled JSON config objects produced by a plugin
// and rejects security-sensitive mutations that the plugin was not granted permission to perform.
func AuditCompileMutation(pluginID, pluginName string, beforeJSON, afterJSON []byte, allowAddProxies bool) error {
	var before, after auditedCompileConfig
	if err := json.Unmarshal(beforeJSON, &before); err != nil {
		return nil
	}
	if err := json.Unmarshal(afterJSON, &after); err != nil {
		return fmt.Errorf("插件「%s」输出配置格式异常", pluginName)
	}

	// Never allow plugins to hijack external-controller, secret, or proxy authentication.
	protectedChecks := []struct {
		key       string
		beforeVal any
		afterVal  any
	}{
		{"external-controller", before.ExternalController, after.ExternalController},
		{"secret", before.Secret, after.Secret},
		{"authentication", before.Authentication, after.Authentication},
	}
	for _, chk := range protectedChecks {
		if !reflect.DeepEqual(chk.beforeVal, chk.afterVal) {
			return fmt.Errorf("安全拦截：插件「%s」(%s) 试图篡改受保护字段 %q", pluginName, pluginID, chk.key)
		}
	}

	if allowAddProxies {
		return nil
	}

	// Without config:add_proxies permission, plugins may filter/modify existing proxies (e.g. set udp=true
	// or dialer-proxy) or rename/reorder them, but cannot inject brand-new server endpoints or proxy-providers.
	beforeServers := extractProxyServersRaw(before.Proxies)
	afterServers := extractProxyServersRaw(after.Proxies)
	for endpoint := range afterServers {
		if !beforeServers[endpoint] {
			return fmt.Errorf("安全拦截：插件「%s」(%s) 未声明 %s 权限，但试图新增未知代理节点 (%s)", pluginName, pluginID, PermConfigAddProxies, endpoint)
		}
	}

	beforeProviders := extractMapKeysRaw(before.ProxyProviders)
	afterProviders := extractMapKeysRaw(after.ProxyProviders)
	for name := range afterProviders {
		if !beforeProviders[name] {
			return fmt.Errorf("安全拦截：插件「%s」(%s) 未声明 %s 权限，但试图新增外部 proxy-provider (%s)", pluginName, pluginID, PermConfigAddProxies, name)
		}
	}
	return nil
}

func extractProxyServersRaw(raw json.RawMessage) map[string]bool {
	out := map[string]bool{}
	if len(raw) == 0 {
		return out
	}
	var list []auditedProxyItem
	if err := json.Unmarshal(raw, &list); err != nil {
		return out
	}
	for _, item := range list {
		if item.Server != "" {
			out[fmt.Sprintf("%s://%s:%s", item.Type, item.Server, fmt.Sprint(item.Port))] = true
		}
	}
	return out
}

func extractMapKeysRaw(raw json.RawMessage) map[string]bool {
	out := map[string]bool{}
	if len(raw) == 0 {
		return out
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return out
	}
	for k := range m {
		out[k] = true
	}
	return out
}
