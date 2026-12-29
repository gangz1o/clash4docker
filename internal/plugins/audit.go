package plugins

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// AuditCompileMutation inspects before/after compiled JSON config objects produced by a plugin
// and rejects security-sensitive mutations that the plugin was not granted permission to perform.
func AuditCompileMutation(pluginID, pluginName string, beforeJSON, afterJSON []byte, allowAddProxies bool) error {
	var before, after map[string]any
	if err := json.Unmarshal(beforeJSON, &before); err != nil {
		return nil
	}
	if err := json.Unmarshal(afterJSON, &after); err != nil {
		return fmt.Errorf("插件「%s」输出配置格式异常", pluginName)
	}

	// Never allow plugins to hijack external-controller, secret, or proxy authentication.
	for _, protectedKey := range []string{"external-controller", "secret", "authentication"} {
		if !reflect.DeepEqual(before[protectedKey], after[protectedKey]) {
			return fmt.Errorf("安全拦截：插件「%s」(%s) 试图篡改受保护字段 %q", pluginName, pluginID, protectedKey)
		}
	}

	if allowAddProxies {
		return nil
	}

	// Without config:add_proxies permission, plugins may filter/modify existing proxies (e.g. set udp=true
	// or dialer-proxy) or rename/reorder them, but cannot inject brand-new server endpoints or proxy-providers.
	beforeServers := extractProxyServers(before["proxies"])
	afterServers := extractProxyServers(after["proxies"])
	for endpoint := range afterServers {
		if !beforeServers[endpoint] {
			return fmt.Errorf("安全拦截：插件「%s」(%s) 未声明 %s 权限，但试图新增未知代理节点 (%s)", pluginName, pluginID, PermConfigAddProxies, endpoint)
		}
	}

	beforeProviders := extractMapKeys(before["proxy-providers"])
	afterProviders := extractMapKeys(after["proxy-providers"])
	for name := range afterProviders {
		if !beforeProviders[name] {
			return fmt.Errorf("安全拦截：插件「%s」(%s) 未声明 %s 权限，但试图新增外部 proxy-provider (%s)", pluginName, pluginID, PermConfigAddProxies, name)
		}
	}
	return nil
}

func extractProxyServers(raw any) map[string]bool {
	out := map[string]bool{}
	list, ok := raw.([]any)
	if !ok {
		return out
	}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		server, _ := m["server"].(string)
		port := fmt.Sprint(m["port"])
		typ, _ := m["type"].(string)
		if server != "" {
			out[fmt.Sprintf("%s://%s:%s", typ, server, port)] = true
		}
	}
	return out
}

func extractMapKeys(raw any) map[string]bool {
	out := map[string]bool{}
	m, ok := raw.(map[string]any)
	if !ok {
		return out
	}
	for k := range m {
		out[k] = true
	}
	return out
}
