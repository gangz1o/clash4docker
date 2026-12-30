package compiler

import (
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

// GeoAssetRequirements reports which Geo databases are referenced by a compiled Mihomo config.
type GeoAssetRequirements struct {
	NeedASN     bool
	NeedGeoSite bool
	NeedGeoIP   bool
}

func (r GeoAssetRequirements) Any() bool {
	return r.NeedASN || r.NeedGeoSite || r.NeedGeoIP
}

func (r GeoAssetRequirements) Merge(other GeoAssetRequirements) GeoAssetRequirements {
	return GeoAssetRequirements{
		NeedASN:     r.NeedASN || other.NeedASN,
		NeedGeoSite: r.NeedGeoSite || other.NeedGeoSite,
		NeedGeoIP:   r.NeedGeoIP || other.NeedGeoIP,
	}
}

// DetectRequiredGeoAssetsForOverrides quickly inspects custom prepend rules, YAML overrides,
// and enabled JS scripts so callers can pre-fetch missing GeoData outside applyMu.
func DetectRequiredGeoAssetsForOverrides(ov config.Overrides) GeoAssetRequirements {
	var req GeoAssetRequirements
	for _, r := range ov.PrependRules {
		if !r.Enabled {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(r.Type)) {
		case "IP-ASN", "SRC-IP-ASN":
			req.NeedASN = true
		case "GEOSITE":
			req.NeedGeoSite = true
		case "GEOIP", "SRC-GEOIP":
			req.NeedGeoIP = true
		}
	}
	if strings.TrimSpace(ov.YAMLOverride) != "" {
		req = req.Merge(DetectRequiredGeoAssets([]byte(ov.YAMLOverride)))
	}
	for _, extra := range ov.ExtraYAMLOverrides {
		if strings.TrimSpace(extra) != "" {
			req = req.Merge(DetectRequiredGeoAssets([]byte(extra)))
		}
	}
	scanScriptText := func(src string) {
		if strings.TrimSpace(src) == "" {
			return
		}
		upper := strings.ToUpper(src)
		if strings.Contains(upper, "IP-ASN,") || strings.Contains(upper, "SRC-IP-ASN,") {
			req.NeedASN = true
		}
		if strings.Contains(upper, "GEOSITE,") || strings.Contains(upper, "GEOSITE:") {
			req.NeedGeoSite = true
		}
		if strings.Contains(upper, "GEOIP,") || strings.Contains(upper, "SRC-GEOIP,") {
			req.NeedGeoIP = true
		}
	}
	if ov.ScriptEnabled {
		scanScriptText(ov.Script)
	}
	for _, extra := range ov.ExtraScripts {
		scanScriptText(extra)
	}
	return req
}

// DetectRequiredGeoAssets inspects rules, sub-rules, and dns sections of a compiled Mihomo YAML
// to determine whether ASN.mmdb, geosite.dat, or geoip.metadb/country.mmdb are required.
func DetectRequiredGeoAssets(rawYAML []byte) GeoAssetRequirements {
	var req GeoAssetRequirements
	_, root, err := parseSelectedMappingDoc(rawYAML, "rules", "sub-rules", "dns")
	if err != nil || root == nil {
		return req
	}

	if rulesNode, _ := findMapValue(root, "rules"); rulesNode != nil {
		scanRuleSequenceForGeo(rulesNode, &req)
	}
	if subNode, _ := findMapValue(root, "sub-rules"); subNode != nil && subNode.Kind == yaml.MappingNode {
		for i := 1; i < len(subNode.Content); i += 2 {
			scanRuleSequenceForGeo(subNode.Content[i], &req)
		}
	}
	if dnsNode, _ := findMapValue(root, "dns"); dnsNode != nil {
		if dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
			dnsNode = dnsNode.Alias
		}
		if dnsNode.Kind == yaml.MappingNode {
			scanDNSNodeForGeo(dnsNode, &req)
		}
	}
	return req
}

func scanRuleSequenceForGeo(seq *yaml.Node, req *GeoAssetRequirements) {
	if seq == nil {
		return
	}
	if seq.Kind == yaml.AliasNode && seq.Alias != nil {
		seq = seq.Alias
	}
	if seq.Kind != yaml.SequenceNode {
		return
	}
	for _, item := range seq.Content {
		if item.Kind != yaml.ScalarNode {
			continue
		}
		upper := strings.ToUpper(strings.TrimSpace(item.Value))
		if upper == "" {
			continue
		}
		if strings.HasPrefix(upper, "IP-ASN,") || strings.HasPrefix(upper, "SRC-IP-ASN,") ||
			strings.Contains(upper, "(IP-ASN,") || strings.Contains(upper, "(SRC-IP-ASN,") {
			req.NeedASN = true
		}
		if strings.HasPrefix(upper, "GEOSITE,") || strings.Contains(upper, "(GEOSITE,") {
			req.NeedGeoSite = true
		}
		if strings.HasPrefix(upper, "GEOIP,") || strings.HasPrefix(upper, "SRC-GEOIP,") ||
			strings.Contains(upper, "(GEOIP,") || strings.Contains(upper, "(SRC-GEOIP,") {
			req.NeedGeoIP = true
		}
	}
}

func scanDNSNodeForGeo(dnsNode *yaml.Node, req *GeoAssetRequirements) {
	if filterNode, _ := findMapValue(dnsNode, "fake-ip-filter"); filterNode != nil {
		scanScalarTreeForGeoPrefixes(filterNode, req)
	}
	if policyNode, _ := findMapValue(dnsNode, "nameserver-policy"); policyNode != nil {
		scanScalarTreeForGeoPrefixes(policyNode, req)
	}
	if fbNode, _ := findMapValue(dnsNode, "fallback-filter"); fbNode != nil {
		if fbNode.Kind == yaml.AliasNode && fbNode.Alias != nil {
			fbNode = fbNode.Alias
		}
		if fbNode.Kind == yaml.MappingNode {
			if geoipVal, _ := findMapValue(fbNode, "geoip"); geoipVal != nil &&
				strings.EqualFold(strings.TrimSpace(geoipVal.Value), "true") {
				req.NeedGeoIP = true
			}
			if gsNode, _ := findMapValue(fbNode, "geosite"); gsNode != nil &&
				gsNode.Kind == yaml.SequenceNode && len(gsNode.Content) > 0 {
				req.NeedGeoSite = true
			}
		}
	}
}

func scanScalarTreeForGeoPrefixes(node *yaml.Node, req *GeoAssetRequirements) {
	if node == nil {
		return
	}
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		node = node.Alias
	}
	switch node.Kind {
	case yaml.ScalarNode:
		lower := strings.ToLower(strings.TrimSpace(node.Value))
		if strings.HasPrefix(lower, "geosite:") {
			req.NeedGeoSite = true
		} else if strings.HasPrefix(lower, "geoip:") {
			req.NeedGeoIP = true
		}
	case yaml.SequenceNode, yaml.MappingNode:
		for _, child := range node.Content {
			scanScalarTreeForGeoPrefixes(child, req)
		}
	}
}
