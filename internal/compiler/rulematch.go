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

// SimulateRuleMatch evaluates top-level `rules` in compiled runtime YAML in order
// and returns the first matching rule.
func SimulateRuleMatch(runtimeYAML []byte, in RuleMatchInput, providerMatcher RuleProviderMatcher) (RuleMatchResult, error) {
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

	for idx, item := range rulesNode.Content {
		if item.Kind != yaml.ScalarNode {
			continue
		}
		line := strings.TrimSpace(item.Value)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		ruleType := strings.ToUpper(strings.TrimSpace(parts[0]))
		if ruleType == "MATCH" || ruleType == "FINAL" {
			target := ""
			if len(parts) >= 2 {
				target = strings.TrimSpace(parts[1])
			}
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
		if len(parts) < 3 {
			continue
		}
		payload := strings.TrimSpace(parts[1])
		target := strings.TrimSpace(parts[2])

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
		case "PROCESS-NAME":
			if proc != "" && strings.EqualFold(proc, payload) {
				return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
			}
		case "GEOIP":
			if strings.EqualFold(payload, "LAN") && hasDstIP && (dstAddr.IsPrivate() || dstAddr.IsLoopback() || dstAddr.IsLinkLocalUnicast()) {
				return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, ""), skippedGeo), nil
			}
			if !strings.EqualFold(payload, "LAN") {
				skippedGeo = append(skippedGeo, line)
			}
		case "GEOSITE":
			skippedGeo = append(skippedGeo, line)
		case "RULE-SET":
			if providerMatcher != nil {
				if ok, entry := providerMatcher(payload, RuleMatchInput{
					Host:    host,
					IP:      ipStr,
					Port:    in.Port,
					SrcIP:   in.SrcIP,
					Process: proc,
				}); ok {
					return withSkippedGeoNote(hit(idx, line, ruleType, payload, target, entry), skippedGeo), nil
				}
			}
		}
	}

	note := "未命中任何显式规则（注意：GEOIP/GEOSITE 需结合实时 DNS 解析与数据库由 Mihomo 内核进一步裁决）"
	if geoNote := formatSkippedGeoNote(skippedGeo); geoNote != "" {
		note = geoNote
	}
	return RuleMatchResult{
		Matched: false,
		Note:    note,
	}, nil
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
