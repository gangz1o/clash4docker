package compiler

import (
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type RuleMatchInput struct {
	Host    string `json:"host"`
	IP      string `json:"ip"`
	Port    int    `json:"port"`
	SrcPort int    `json:"srcPort"`
	SrcIP   string `json:"srcIp"`
	Process string `json:"process"`
}

type RuleMatchResult struct {
	Matched      bool   `json:"matched"`
	RuleIndex    int    `json:"ruleIndex"`
	Rule         string `json:"rule"`
	RuleType     string `json:"ruleType"`
	Payload      string `json:"payload"`
	Target       string `json:"target"`
	MatchedEntry string `json:"matchedEntry,omitempty"`
	Note         string `json:"note,omitempty"`
}

// RuleProviderMatcher checks whether a named RULE-SET matches the input and returns the matched line.
type RuleProviderMatcher func(providerName string, input RuleMatchInput) (matched bool, matchedLine string)

// RuleMatchOptions provides optional callbacks for external rule providers and local MMDB lookups.
type RuleMatchOptions struct {
	ProviderMatcher RuleProviderMatcher
	ASNLookup       func(ip netip.Addr) (asn string, org string, ok bool)
	GeoIPLookup     func(ip netip.Addr) (codes []string, ok bool)
}

// SimulateRuleMatch evaluates top-level `rules` in compiled runtime YAML in order
// and returns the first matching rule.
func SimulateRuleMatch(runtimeYAML []byte, in RuleMatchInput, providerMatcher RuleProviderMatcher) (RuleMatchResult, error) {
	return SimulateRuleMatchWithOptions(runtimeYAML, in, RuleMatchOptions{ProviderMatcher: providerMatcher})
}

// SimulateRuleMatchWithOptions evaluates top-level `rules` with optional RULE-SET and MMDB callbacks.
func SimulateRuleMatchWithOptions(runtimeYAML []byte, in RuleMatchInput, opts RuleMatchOptions) (RuleMatchResult, error) {
	_, root, err := parseSelectedMappingDoc(runtimeYAML, "rules")
	if err != nil {
		return RuleMatchResult{}, err
	}
	rulesNode, _ := findMapValue(root, "rules")
	if rulesNode == nil || rulesNode.Kind != yaml.SequenceNode {
		return RuleMatchResult{Matched: false, Note: "当前运行配置中不包含 rules 列表"}, nil
	}

	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(in.Host), "."))
	ipStr := strings.TrimSpace(in.IP)
	if ipStr == "" && host != "" {
		if _, parseErr := netip.ParseAddr(host); parseErr == nil {
			ipStr = host
		}
	}
	var dstAddr netip.Addr
	hasDstIP := false
	if ipStr != "" {
		if a, err := netip.ParseAddr(ipStr); err == nil {
			dstAddr = a.Unmap()
			hasDstIP = true
		}
	}
	var srcAddr netip.Addr
	hasSrcIP := false
	if s := strings.TrimSpace(in.SrcIP); s != "" {
		if a, err := netip.ParseAddr(s); err == nil {
			srcAddr = a.Unmap()
			hasSrcIP = true
		}
	}
	proc := strings.TrimSpace(in.Process)
	skippedGeo := make([]string, 0)

	// Cache per-call MMDB results so multiple IP-ASN / GEOIP rules only query once.
	var (
		dstASNChecked bool
		dstASN        string
		dstASNOrg     string
		dstASNOk      bool
		srcASNChecked bool
		srcASN        string
		srcASNOrg     string
		srcASNOk      bool
		dstGeoChecked bool
		dstGeoCodes   []string
		dstGeoOk      bool
	)

	for idx, item := range rulesNode.Content {
		if item.Kind != yaml.ScalarNode {
			continue
		}
		line := strings.TrimSpace(item.Value)
		if line == "" {
			continue
		}
		ruleType, payload, target, ok := splitRuleLine(line)
		if !ok {
			continue
		}
		if ruleType == "MATCH" || ruleType == "FINAL" {
			res := RuleMatchResult{
				Matched:   true,
				RuleIndex: idx + 1,
				Rule:      line,
				RuleType:  ruleType,
				Target:    target,
			}
			if note := formatSkippedGeoNote(skippedGeo); note != "" {
				res.Note = note
			}
			return res, nil
		}

		switch ruleType {
		case "DOMAIN":
			if host != "" && strings.EqualFold(host, payload) {
				return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
			}
		case "DOMAIN-SUFFIX":
			sfx := strings.ToLower(strings.TrimPrefix(payload, "."))
			if host != "" && (host == sfx || strings.HasSuffix(host, "."+sfx)) {
				return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
			}
		case "DOMAIN-KEYWORD":
			if host != "" && strings.Contains(host, strings.ToLower(payload)) {
				return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
			}
		case "DOMAIN-REGEX":
			if host != "" {
				if re, err := regexp.Compile(payload); err == nil && re.MatchString(host) {
					return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
				}
			}
		case "IP-CIDR", "IP-CIDR6":
			if hasDstIP {
				if pfx, err := netip.ParsePrefix(payload); err == nil && pfx.Contains(dstAddr) {
					return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
				}
			}
		case "SRC-IP-CIDR":
			if hasSrcIP {
				if pfx, err := netip.ParsePrefix(payload); err == nil && pfx.Contains(srcAddr) {
					return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
				}
			}
		case "DST-PORT":
			if in.Port > 0 && matchPortExpr(in.Port, payload) {
				return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
			}
		case "SRC-PORT":
			if in.SrcPort > 0 && matchPortExpr(in.SrcPort, payload) {
				return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
			}
		case "PROCESS-NAME":
			if proc != "" && strings.EqualFold(proc, payload) {
				return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
			}
		case "IP-ASN":
			wantASN := NormalizeRulePayload("IP-ASN", payload)
			if hasDstIP && opts.ASNLookup != nil {
				if !dstASNChecked {
					dstASN, dstASNOrg, dstASNOk = opts.ASNLookup(dstAddr)
					dstASNChecked = true
				}
				if dstASNOk {
					if dstASN == wantASN {
						entry := "AS" + dstASN
						if dstASNOrg != "" {
							entry += " " + dstASNOrg
						}
						return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, entry), skippedGeo), nil
					}
					continue
				}
			}
			skippedGeo = append(skippedGeo, line)
		case "SRC-IP-ASN":
			wantASN := NormalizeRulePayload("SRC-IP-ASN", payload)
			if hasSrcIP && opts.ASNLookup != nil {
				if !srcASNChecked {
					srcASN, srcASNOrg, srcASNOk = opts.ASNLookup(srcAddr)
					srcASNChecked = true
				}
				if srcASNOk {
					if srcASN == wantASN {
						entry := "AS" + srcASN
						if srcASNOrg != "" {
							entry += " " + srcASNOrg
						}
						return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, entry), skippedGeo), nil
					}
					continue
				}
			}
			skippedGeo = append(skippedGeo, line)
		case "GEOIP":
			if strings.EqualFold(payload, "LAN") && hasDstIP && (dstAddr.IsPrivate() || dstAddr.IsLoopback() || dstAddr.IsLinkLocalUnicast()) {
				return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, "LAN"), skippedGeo), nil
			}
			if !strings.EqualFold(payload, "LAN") {
				if hasDstIP && opts.GeoIPLookup != nil {
					if !dstGeoChecked {
						dstGeoCodes, dstGeoOk = opts.GeoIPLookup(dstAddr)
						dstGeoChecked = true
					}
					if dstGeoOk {
						for _, code := range dstGeoCodes {
							if strings.EqualFold(code, payload) {
								return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, code), skippedGeo), nil
							}
						}
						continue
					}
				}
				skippedGeo = append(skippedGeo, line)
			}
		case "GEOSITE":
			skippedGeo = append(skippedGeo, line)
		case "RULE-SET":
			if opts.ProviderMatcher != nil {
				if ok, entry := opts.ProviderMatcher(payload, RuleMatchInput{
					Host:    host,
					IP:      ipStr,
					Port:    in.Port,
					SrcPort: in.SrcPort,
					SrcIP:   in.SrcIP,
					Process: proc,
				}); ok {
					return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, entry), skippedGeo), nil
				}
			}
		}
	}

	note := "未命中任何显式规则（注意：GEOIP/GEOSITE/IP-ASN 需结合实时 DNS 解析与 Geo 数据库由 Mihomo 内核进一步裁决）"
	if geoNote := formatSkippedGeoNote(skippedGeo); geoNote != "" {
		note = geoNote
	}
	return RuleMatchResult{
		Matched: false,
		Note:    note,
	}, nil
}

// splitRuleLine mirrors Mihomo's ParseRulePayload, preserving commas inside regex payloads.
func splitRuleLine(line string) (ruleType, payload, target string, ok bool) {
	parts := strings.Split(line, ",")
	if len(parts) < 2 {
		return "", "", "", false
	}
	ruleType = strings.ToUpper(strings.TrimSpace(parts[0]))
	if ruleType == "MATCH" || ruleType == "FINAL" {
		return ruleType, "", strings.TrimSpace(parts[1]), true
	}
	if len(parts) < 3 {
		return "", "", "", false
	}
	switch ruleType {
	case "DOMAIN-REGEX", "PROCESS-NAME-REGEX", "PROCESS-PATH-REGEX":
		target = strings.TrimSpace(parts[len(parts)-1])
		payload = strings.TrimSpace(strings.Join(parts[1:len(parts)-1], ","))
		return ruleType, payload, target, payload != "" && target != ""
	default:
		return ruleType, strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2]), true
	}
}

func withSkippedGeoNote(res RuleMatchResult, skippedGeo []string) RuleMatchResult {
	if note := formatSkippedGeoNote(skippedGeo); note != "" {
		res.Note = note
	}
	return res
}

func formatSkippedGeoNote(skipped []string) string {
	if len(skipped) == 0 {
		return ""
	}
	shown := skipped
	more := ""
	if len(shown) > 4 {
		shown = skipped[:4]
		more = " 等"
	}
	return "注意：模拟匹配无法离线解析 Geo 数据库，此前跳过了 " + strconv.Itoa(len(skipped)) + " 条规则（" + strings.Join(shown, "、") + more + "），实际流量可能已被其优先命中"
}

func hit(idx int, line, ruleType, payload, target, matchedEntry string) RuleMatchResult {
	return RuleMatchResult{
		Matched:      true,
		RuleIndex:    idx + 1,
		Rule:         line,
		RuleType:     ruleType,
		Payload:      payload,
		Target:       target,
		MatchedEntry: matchedEntry,
	}
}

func matchPortExpr(port int, expr string) bool {
	for _, seg := range strings.Split(expr, "/") {
		seg = strings.TrimSpace(seg)
		if a, b, ok := strings.Cut(seg, "-"); ok {
			lo, err1 := strconv.Atoi(strings.TrimSpace(a))
			hi, err2 := strconv.Atoi(strings.TrimSpace(b))
			if err1 == nil && err2 == nil && port >= lo && port <= hi {
				return true
			}
			continue
		}
		if p, err := strconv.Atoi(seg); err == nil && p == port {
			return true
		}
	}
	return false
}
