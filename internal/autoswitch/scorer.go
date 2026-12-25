package autoswitch

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
)

var nonCandidateBuiltins = map[string]bool{
	"DIRECT":     true,
	"REJECT":     true,
	"REJECT-DROP": true,
	"COMPATIBLE": true,
	"PASS":       true,
	"GLOBAL":     true,
}

var groupProxyTypes = map[string]bool{
	"Selector":    true,
	"URLTest":     true,
	"Fallback":    true,
	"LoadBalance": true,
	"Smart":       true,
	"Relay":       true,
}

type SwitchDecision struct {
	ShouldSwitch bool
	TargetNode   string
	Reason       string
	Failover     bool
}

// ResolveWeights returns effective (latencyWeight, riskWeight) for a policy.
func ResolveWeights(p config.AutoSwitchPolicy) (int, int) {
	switch p.Mode {
	case config.AutoSwitchRiskFirst:
		return 25, 75
	case config.AutoSwitchLatencyFirst:
		return 80, 20
	case config.AutoSwitchCustom:
		lw, rw := p.LatencyWeight, p.RiskWeight
		if lw < 0 {
			lw = 0
		}
		if rw < 0 {
			rw = 0
		}
		if lw == 0 && rw == 0 {
			return 50, 50
		}
		return lw, rw
	default:
		return 50, 50
	}
}

// ScoreLatency converts RTT in ms into a [0, 100] score (higher is better).
func ScoreLatency(latencyMs, maxLatencyMs int) float64 {
	if latencyMs <= 0 {
		return 0
	}
	if maxLatencyMs <= 0 {
		maxLatencyMs = 1500
	}
	ratio := float64(latencyMs) / float64(maxLatencyMs)
	raw := 100.0 * (1.0 - ratio)
	if raw < 5.0 {
		raw = 5.0
	}
	if raw > 100.0 {
		raw = 100.0
	}
	return round1(raw)
}

// ScorePurity converts an IP risk score (0=cleanest, 100=worst) into a [0, 100] score (higher is better).
func ScorePurity(riskScore int) float64 {
	if riskScore < 0 {
		return 0
	}
	if riskScore > 100 {
		riskScore = 100
	}
	return round1(100.0 - float64(riskScore))
}

const unprobedRiskPenalty = 85

// ScoreNode computes latency, purity, and weighted total scores for a single candidate.
func ScoreNode(p config.AutoSwitchPolicy, latencyMs, riskScore int, hasRisk bool) (latScore, purScore, total float64) {
	return ScoreNodeWithPolicy(p, latencyMs, riskScore, hasRisk, false)
}

// ScoreNodeWithPolicy computes latency, purity, and weighted total scores.
// When penalizeUnprobed is true and p.EnableRiskCheck is enabled, nodes without a valid risk score
// receive a conservative equivalent riskScore=85 penalty so they cannot outscore probed nodes.
func ScoreNodeWithPolicy(p config.AutoSwitchPolicy, latencyMs, riskScore int, hasRisk, penalizeUnprobed bool) (latScore, purScore, total float64) {
	latScore = ScoreLatency(latencyMs, p.MaxLatencyMs)
	if latScore <= 0 {
		return 0, 0, 0
	}
	if !p.EnableRiskCheck {
		return latScore, 0, latScore
	}
	if !hasRisk || riskScore < 0 {
		if !penalizeUnprobed {
			return latScore, 0, latScore
		}
		purScore = ScorePurity(unprobedRiskPenalty)
		lw, rw := ResolveWeights(p)
		total = (float64(lw)*latScore + float64(rw)*purScore) / float64(lw+rw)
		return latScore, purScore, round1(total)
	}
	purScore = ScorePurity(riskScore)
	lw, rw := ResolveWeights(p)
	total = (float64(lw)*latScore + float64(rw)*purScore) / float64(lw+rw)
	return latScore, purScore, round1(total)
}

// FilterCandidates returns leaf proxy node names inside targetGroup matching the optional regex filter.
func FilterCandidates(targetGroup mihomo.ProxyInfo, allProxies map[string]mihomo.ProxyInfo, filterRegex string) ([]string, error) {
	var re *regexp.Regexp
	if strings.TrimSpace(filterRegex) != "" {
		compiled, err := regexp.Compile(strings.TrimSpace(filterRegex))
		if err != nil {
			return nil, fmt.Errorf("无效的节点过滤正则: %w", err)
		}
		re = compiled
	}

	seen := make(map[string]bool, len(targetGroup.All))
	out := make([]string, 0, len(targetGroup.All))
	for _, name := range targetGroup.All {
		if seen[name] || nonCandidateBuiltins[strings.ToUpper(name)] {
			continue
		}
		seen[name] = true
		if info, ok := allProxies[name]; ok {
			if groupProxyTypes[info.Type] || info.Hidden {
				continue
			}
		}
		if re != nil && !re.MatchString(name) {
			continue
		}
		out = append(out, name)
	}
	return out, nil
}

// SortEvaluations orders alive nodes by TotalScore desc, LatencyMs asc, then Node name asc.
func SortEvaluations(evals []config.NodeEvaluation) {
	sort.SliceStable(evals, func(i, j int) bool {
		a, b := evals[i], evals[j]
		if a.Alive != b.Alive {
			return a.Alive
		}
		if a.Alive && a.TotalScore != b.TotalScore {
			return a.TotalScore > b.TotalScore
		}
		if a.Alive && a.LatencyMs != b.LatencyMs {
			return a.LatencyMs < b.LatencyMs
		}
		return a.Node < b.Node
	})
}

// DecideSwitch evaluates whether to switch target group from currentNode to a better candidate,
// enforcing hysteresis (MinScoreDelta), cooldown (CooldownMinutes), and immediate failover.
func DecideSwitch(
	policy config.AutoSwitchPolicy,
	currentNode string,
	prevState config.PolicyRuntimeState,
	evals []config.NodeEvaluation,
	now time.Time,
) SwitchDecision {
	sorted := append([]config.NodeEvaluation(nil), evals...)
	SortEvaluations(sorted)

	// When risk check is enabled and at least one alive candidate has a valid risk score,
	// pick the best candidate strictly from risk-probed nodes to avoid Top-K oscillation.
	anyRiskProbed := false
	if policy.EnableRiskCheck {
		for i := range sorted {
			if sorted[i].Alive && sorted[i].RiskScore >= 0 {
				anyRiskProbed = true
				break
			}
		}
	}

	var best *config.NodeEvaluation
	for i := range sorted {
		if !sorted[i].Alive {
			continue
		}
		if anyRiskProbed && sorted[i].RiskScore < 0 {
			continue
		}
		best = &sorted[i]
		break
	}
	if best == nil {
		for i := range sorted {
			if sorted[i].Alive {
				best = &sorted[i]
				break
			}
		}
	}
	if best == nil {
		return SwitchDecision{
			ShouldSwitch: false,
			TargetNode:   currentNode,
			Reason:       "所有候选节点测速不可达，保持当前节点",
		}
	}

	var current *config.NodeEvaluation
	for i := range sorted {
		if sorted[i].Node == currentNode {
			current = &sorted[i]
			break
		}
	}

	// Case 1: current node is not in filtered candidate set or unreachable -> immediate failover.
	if current == nil || !current.Alive {
		return SwitchDecision{
			ShouldSwitch: best.Node != currentNode,
			TargetNode:   best.Node,
			Failover:     true,
			Reason:       fmt.Sprintf("当前节点不可用或不在候选范围，自动切至 %s（综合 %.1f 分 / %dms）", best.Node, best.TotalScore, best.LatencyMs),
		}
	}

	// Case 2: current node exceeds MaxRiskScore -> immediate failover if a cleaner node exists.
	if policy.EnableRiskCheck && policy.MaxRiskScore > 0 && current.RiskScore >= policy.MaxRiskScore {
		// Prefer best node whose risk score is below threshold (or strictly lower risk).
		var cleaner *config.NodeEvaluation
		for i := range sorted {
			cand := &sorted[i]
			if !cand.Alive || cand.Node == current.Node {
				continue
			}
			if cand.RiskScore >= 0 && cand.RiskScore < policy.MaxRiskScore {
				cleaner = cand
				break
			}
		}
		if cleaner == nil && best.Node != current.Node && (best.RiskScore < current.RiskScore || best.TotalScore > current.TotalScore) {
			cleaner = best
		}
		if cleaner != nil {
			return SwitchDecision{
				ShouldSwitch: true,
				TargetNode:   cleaner.Node,
				Failover:     true,
				Reason: fmt.Sprintf(
					"当前节点 %s 风控值 %d 触发熔断阈值 (%d)，紧急切至 %s（风控 %d / 综合 %.1f）",
					current.Node, current.RiskScore, policy.MaxRiskScore, cleaner.Node, cleaner.RiskScore, cleaner.TotalScore,
				),
			}
		}
	}

	// Case 3: current node is already the best.
	if best.Node == current.Node {
		return SwitchDecision{
			ShouldSwitch: false,
			TargetNode:   current.Node,
			Reason:       fmt.Sprintf("当前节点 %s 已是综合最优（%.1f 分 / %dms）", current.Node, current.TotalScore, current.LatencyMs),
		}
	}

	// Case 4: cooldown check.
	if policy.CooldownMinutes > 0 && !prevState.LastSwitchedAt.IsZero() {
		cooldown := time.Duration(policy.CooldownMinutes) * time.Minute
		elapsed := now.Sub(prevState.LastSwitchedAt)
		if elapsed < cooldown {
			remain := (cooldown - elapsed).Round(time.Second)
			return SwitchDecision{
				ShouldSwitch: false,
				TargetNode:   current.Node,
				Reason:       fmt.Sprintf("冷却期内暂不切换（剩余 %s；最优候选 %s 领先 %.1f 分）", remain, best.Node, best.TotalScore-current.TotalScore),
			}
		}
	}

	// Case 5: hysteresis delta check.
	delta := round1(best.TotalScore - current.TotalScore)
	if delta < policy.MinScoreDelta {
		return SwitchDecision{
			ShouldSwitch: false,
			TargetNode:   current.Node,
			Reason:       fmt.Sprintf("候选 %s（%.1f）较当前 %s（%.1f）仅领先 %.1f 分，低于切换阈值 %.1f", best.Node, best.TotalScore, current.Node, current.TotalScore, delta, policy.MinScoreDelta),
		}
	}

	return SwitchDecision{
		ShouldSwitch: true,
		TargetNode:   best.Node,
		Reason:       fmt.Sprintf("切换至更优节点 %s（%.1f 分 vs 当前 %.1f 分，领先 +%.1f）", best.Node, best.TotalScore, current.TotalScore, delta),
	}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
