package compiler

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

func hasLocalGeositeDat(configDir string) bool {
	configDir = strings.TrimSpace(configDir)
	if configDir == "" {
		return true
	}
	info, err := os.Stat(filepath.Join(configDir, "geosite.dat"))
	return err == nil && !info.IsDir() && info.Size() > 0
}

func hasLocalGeoIP(configDir string) bool {
	configDir = strings.TrimSpace(configDir)
	if configDir == "" {
		return true
	}
	for _, name := range []string{"geoip.metadb", "country.mmdb", "Country.mmdb"} {
		info, err := os.Stat(filepath.Join(configDir, name))
		if err == nil && !info.IsDir() && info.Size() > 0 {
			return true
		}
	}
	return false
}

// sanitizeSynthesizedDNS strips geosite:* selectors when geosite.dat is not installed on disk
// and disables fallback-filter.geoip when no GeoIP database is installed on disk,
// preventing Mihomo startup from blocking on a GitHub download.
func sanitizeSynthesizedDNS(d config.DNSSettings, configDir string) config.DNSSettings {
	if !hasLocalGeoIP(configDir) {
		d.FallbackFilterGeoIP = false
	}
	if hasLocalGeositeDat(configDir) {
		return d
	}
	if len(d.FakeIPFilter) > 0 {
		filtered := make([]string, 0, len(d.FakeIPFilter))
		for _, item := range d.FakeIPFilter {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(item)), "geosite:") {
				continue
			}
			filtered = append(filtered, item)
		}
		d.FakeIPFilter = filtered
	}
	if len(d.NameserverPolicy) > 0 {
		cleaned := make(map[string]string, len(d.NameserverPolicy))
		for k, v := range d.NameserverPolicy {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(k)), "geosite:") {
				continue
			}
			cleaned[k] = v
		}
		d.NameserverPolicy = cleaned
	}
	return d
}

func ensureFakeIPFilterEntries(dnsNode *yaml.Node, required []string) error {
	if dnsNode == nil || dnsNode.Kind != yaml.MappingNode || len(required) == 0 {
		return nil
	}
	filterNode, idx := findMapValue(dnsNode, "fake-ip-filter")
	if filterNode != nil && filterNode.Kind == yaml.AliasNode && filterNode.Alias != nil {
		filterNode = cloneNode(filterNode.Alias)
		setMapValue(dnsNode, "fake-ip-filter", filterNode)
	}
	if idx < 0 || filterNode == nil || filterNode.Kind != yaml.SequenceNode {
		return setMapScalar(dnsNode, "fake-ip-filter", required)
	}
	seen := make(map[string]struct{}, len(filterNode.Content))
	for _, item := range filterNode.Content {
		if item.Kind == yaml.ScalarNode {
			seen[strings.ToLower(strings.TrimSpace(item.Value))] = struct{}{}
		}
	}
	for _, entry := range required {
		key := strings.ToLower(strings.TrimSpace(entry))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		filterNode.Content = append(filterNode.Content, &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: entry,
		})
	}
	return nil
}

// applyGatewayConstraints enforces host-managed transparent gateway invariants for OpenWrt / Merlin.
func applyGatewayConstraints(root *yaml.Node, s config.Settings, opts Options) error {
	if opts.RoutingMark > 0 {
		if err := setMapScalar(root, "routing-mark", opts.RoutingMark); err != nil {
			return err
		}
	}
	if opts.ForceRedirPort > 0 {
		if err := setMapScalar(root, "redir-port", opts.ForceRedirPort); err != nil {
			return err
		}
	}
	if opts.ForceTProxyPort > 0 {
		if err := setMapScalar(root, "tproxy-port", opts.ForceTProxyPort); err != nil {
			return err
		}
	}
	proxyMode := strings.ToLower(strings.TrimSpace(opts.ProxyMode))
	switch proxyMode {
	case "tproxy", "redir", "redir-tproxy":
		if err := setMapScalar(root, "tun", map[string]any{"enable": false}); err != nil {
			return err
		}
	case "tun":
		tunSettings := s.TUN
		if !tunSettings.Managed {
			tunSettings = config.DefaultTUNSettings()
		}
		tunSettings.Managed = true
		tunSettings.Enable = true
		if opts.DisableTUNAutoRedirect {
			tunSettings.AutoRedirect = false
		}
		if dev := strings.TrimSpace(opts.ForceTUNDevice); dev != "" {
			tunSettings.Device = dev
		}
		if len(opts.TUNRouteExcludeCIDRs) > 0 {
			tunSettings.RouteExcludeAddress = cleanStringList(append(append([]string{}, tunSettings.RouteExcludeAddress...), opts.TUNRouteExcludeCIDRs...))
		}
		adjusted := s
		adjusted.TUN = tunSettings
		if err := applyTUN(root, adjusted, opts.ConfigDir); err != nil {
			return err
		}
	}
	transparentProxyActive := proxyMode != "" && proxyMode != "off"
	if listen := strings.TrimSpace(opts.EnsureDNSListen); listen != "" {
		if !hasEnabledDNS(root) {
			dnsCfg := s.DNS
			if len(dnsCfg.Nameserver) == 0 {
				dnsCfg = config.DefaultDNSSettings()
			}
			dnsCfg = sanitizeSynthesizedDNS(dnsCfg, opts.ConfigDir)
			dnsCfg.Listen = listen
			if !transparentProxyActive {
				// Without transparent proxy routing 198.18.0.0/15 into Mihomo, fake-ip
				// would resolve every LAN domain into an unroutable blackhole address.
				dnsCfg.EnhancedMode = "redir-host"
			}
			if err := writeDNSBlock(root, dnsCfg); err != nil {
				return err
			}
		} else {
			dnsNode, _ := findMapValue(root, "dns")
			if dnsNode != nil && dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
				dnsNode = cloneNode(dnsNode.Alias)
				setMapValue(root, "dns", dnsNode)
			}
			if dnsNode != nil && dnsNode.Kind == yaml.MappingNode {
				if err := setMapScalar(dnsNode, "enable", true); err != nil {
					return err
				}
				if err := setMapScalar(dnsNode, "listen", listen); err != nil {
					return err
				}
				if !transparentProxyActive {
					if err := setMapScalar(dnsNode, "enhanced-mode", "redir-host"); err != nil {
						return err
					}
				}
			}
		}
	}
	if (strings.TrimSpace(opts.EnsureDNSListen) != "" || transparentProxyActive) && hasEnabledDNS(root) {
		dnsNode, _ := findMapValue(root, "dns")
		if dnsNode != nil && dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
			dnsNode = cloneNode(dnsNode.Alias)
			setMapValue(root, "dns", dnsNode)
		}
		if err := ensureFakeIPFilterEntries(dnsNode, config.GatewayEssentialFakeIPFilters); err != nil {
			return err
		}
	}
	return nil
}
