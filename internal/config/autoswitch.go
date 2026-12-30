package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultAutoSwitchProbePort = 17899
	DefaultAutoSwitchRiskTopK  = 12
)

type AutoSwitchMode string

const (
	AutoSwitchBalanced     AutoSwitchMode = "balanced"
	AutoSwitchRiskFirst    AutoSwitchMode = "risk_first"
	AutoSwitchLatencyFirst AutoSwitchMode = "latency_first"
	AutoSwitchCustom       AutoSwitchMode = "custom"
)

type RiskProvider string

const (
	RiskProviderAuto  RiskProvider = "auto"
	RiskProviderPing0 RiskProvider = "ping0"
)

type AutoSwitchPolicy struct {
	ID              string         `yaml:"id" json:"id"`
	Name            string         `yaml:"name" json:"name"`
	Enabled         bool           `yaml:"enabled" json:"enabled"`
	Group           string         `yaml:"group" json:"group"`
	NodeFilter      string         `yaml:"node_filter,omitempty" json:"nodeFilter"`
	Mode            AutoSwitchMode `yaml:"mode" json:"mode"`
	LatencyWeight   int            `yaml:"latency_weight" json:"latencyWeight"`
	RiskWeight      int            `yaml:"risk_weight" json:"riskWeight"`
	EnableRiskCheck bool           `yaml:"enable_risk_check" json:"enableRiskCheck"`
	RiskProvider    RiskProvider   `yaml:"risk_provider" json:"riskProvider"`
	RiskTopK        int            `yaml:"risk_top_k,omitempty" json:"riskTopK,omitempty"`
	IntervalMinutes int            `yaml:"interval_minutes" json:"intervalMinutes"`
	TestURL         string         `yaml:"test_url,omitempty" json:"testUrl"`
	TimeoutMs       int            `yaml:"timeout_ms" json:"timeoutMs"`
	MinScoreDelta   float64        `yaml:"min_score_delta" json:"minScoreDelta"`
	CooldownMinutes int            `yaml:"cooldown_minutes" json:"cooldownMinutes"`
	MaxRiskScore    int            `yaml:"max_risk_score" json:"maxRiskScore"`
	MaxLatencyMs    int            `yaml:"max_latency_ms" json:"maxLatencyMs"`
}

type NodeEvaluation struct {
	Node         string    `yaml:"node" json:"node"`
	Alive        bool      `yaml:"alive" json:"alive"`
	LatencyMs    int       `yaml:"latency_ms" json:"latencyMs"`
	EgressIP     string    `yaml:"egress_ip,omitempty" json:"egressIp,omitempty"`
	CountryCode  string    `yaml:"country_code,omitempty" json:"countryCode,omitempty"`
	IPType       string    `yaml:"ip_type,omitempty" json:"ipType,omitempty"`
	RiskScore    int       `yaml:"risk_score" json:"riskScore"` // 0-100; -1 if unavailable/disabled
	RiskLevel    string    `yaml:"risk_level,omitempty" json:"riskLevel,omitempty"`
	RiskSource   string    `yaml:"risk_source,omitempty" json:"riskSource,omitempty"`
	LatencyScore float64   `yaml:"latency_score" json:"latencyScore"`
	PurityScore  float64   `yaml:"purity_score" json:"purityScore"`
	TotalScore   float64   `yaml:"total_score" json:"totalScore"`
	Error        string    `yaml:"error,omitempty" json:"error,omitempty"`
	CheckedAt    time.Time `yaml:"checked_at" json:"checkedAt,omitzero"`
}

type PolicyRuntimeState struct {
	PolicyID       string           `yaml:"policy_id" json:"policyId"`
	CurrentNode    string           `yaml:"current_node,omitempty" json:"currentNode,omitempty"`
	LastSelected   string           `yaml:"last_selected,omitempty" json:"lastSelected,omitempty"`
	LastSwitchedAt time.Time        `yaml:"last_switched_at,omitempty" json:"lastSwitchedAt,omitzero"`
	LastRunAt      time.Time        `yaml:"last_run_at,omitempty" json:"lastRunAt,omitzero"`
	LastReason     string           `yaml:"last_reason,omitempty" json:"lastReason,omitempty"`
	LastError      string           `yaml:"last_error,omitempty" json:"lastError,omitempty"`
	Scores         []NodeEvaluation `yaml:"scores,omitempty" json:"scores,omitempty"`
}

type AutoSwitchConfig struct {
	ProbePort int                           `yaml:"probe_port,omitempty" json:"probePort"`
	Policies  []AutoSwitchPolicy            `yaml:"policies" json:"policies"`
	States    map[string]PolicyRuntimeState `yaml:"states,omitempty" json:"states"`
}

func DefaultAutoSwitchConfig() AutoSwitchConfig {
	return AutoSwitchConfig{
		ProbePort: DefaultAutoSwitchProbePort,
		Policies:  []AutoSwitchPolicy{},
		States:    map[string]PolicyRuntimeState{},
	}
}

func (c AutoSwitchConfig) HasEnabledRiskPolicy() bool {
	for _, p := range c.Policies {
		if p.Enabled && p.EnableRiskCheck {
			return true
		}
	}
	return false
}

func (c AutoSwitchConfig) EffectiveProbePort() int {
	if c.ProbePort >= 1024 && c.ProbePort <= 65535 {
		return c.ProbePort
	}
	return DefaultAutoSwitchProbePort
}

func NormalizeAndValidateAutoSwitchPolicy(p AutoSwitchPolicy) (AutoSwitchPolicy, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Group = strings.TrimSpace(p.Group)
	p.NodeFilter = strings.TrimSpace(p.NodeFilter)
	p.TestURL = strings.TrimSpace(p.TestURL)

	if p.Group == "" {
		return p, errors.New("目标策略组不能为空")
	}
	if p.Name == "" {
		p.Name = p.Group + " 智能选路"
	}
	if p.NodeFilter != "" {
		if _, err := regexp.Compile(p.NodeFilter); err != nil {
			return p, fmt.Errorf("节点过滤正则无效: %w", err)
		}
	}

	switch p.Mode {
	case "", AutoSwitchBalanced:
		p.Mode = AutoSwitchBalanced
		p.LatencyWeight = 50
		p.RiskWeight = 50
	case AutoSwitchRiskFirst:
		p.LatencyWeight = 25
		p.RiskWeight = 75
	case AutoSwitchLatencyFirst:
		p.LatencyWeight = 80
		p.RiskWeight = 20
	case AutoSwitchCustom:
		if p.LatencyWeight < 0 || p.RiskWeight < 0 || (p.LatencyWeight == 0 && p.RiskWeight == 0) {
			return p, errors.New("自定义模式下延迟权重与风控权重必须为非负数且不能同时为 0")
		}
	default:
		return p, fmt.Errorf("不支持的评分模式: %s", p.Mode)
	}

	switch p.RiskProvider {
	case "", RiskProviderAuto:
		p.RiskProvider = RiskProviderAuto
	case RiskProviderPing0:
		p.RiskProvider = RiskProviderPing0
	default:
		return p, fmt.Errorf("不支持的风控数据源: %s", p.RiskProvider)
	}

	if p.RiskTopK <= 0 {
		p.RiskTopK = DefaultAutoSwitchRiskTopK
	}
	if p.RiskTopK > 50 {
		p.RiskTopK = 50
	}
	if p.IntervalMinutes <= 0 {
		p.IntervalMinutes = 10
	}
	if p.IntervalMinutes > 1440 {
		p.IntervalMinutes = 1440
	}
	if p.TestURL == "" {
		p.TestURL = "https://www.gstatic.com/generate_204"
	}
	if p.TimeoutMs <= 0 {
		p.TimeoutMs = 5000
	}
	if p.TimeoutMs < 1000 {
		p.TimeoutMs = 1000
	}
	if p.TimeoutMs > 30000 {
		p.TimeoutMs = 30000
	}
	if p.MinScoreDelta < 0 {
		p.MinScoreDelta = 0
	}
	if p.MinScoreDelta > 100 {
		p.MinScoreDelta = 100
	}
	if p.CooldownMinutes < 0 {
		p.CooldownMinutes = 0
	}
	if p.CooldownMinutes > 1440 {
		p.CooldownMinutes = 1440
	}
	if p.MaxRiskScore < 0 {
		p.MaxRiskScore = 0
	}
	if p.MaxRiskScore > 100 {
		p.MaxRiskScore = 100
	}
	if p.MaxLatencyMs <= 0 {
		p.MaxLatencyMs = 1500
	}
	if p.MaxLatencyMs < 200 {
		p.MaxLatencyMs = 200
	}
	if p.ID == "" {
		p.ID = NewID("asw")
	}
	return p, nil
}

func (s *Store) LoadAutoSwitch() (AutoSwitchConfig, error) {
	path := filepath.Join(s.stateDir, "autoswitch.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.autoSwitchCached && s.autoSwitchStamp == stamp {
		cp := cloneAutoSwitchConfig(s.autoSwitchCache)
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(path)
	if s.autoSwitchCached && s.autoSwitchStamp == stamp {
		return cloneAutoSwitchConfig(s.autoSwitchCache), nil
	}

	out := DefaultAutoSwitchConfig()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.autoSwitchCache = cloneAutoSwitchConfig(out)
		s.autoSwitchStamp = FileStamp{Exists: false}
		s.autoSwitchCached = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("parse autoswitch.yaml: %w", err)
	}
	if out.ProbePort < 1024 || out.ProbePort > 65535 {
		out.ProbePort = DefaultAutoSwitchProbePort
	}
	if out.Policies == nil {
		out.Policies = []AutoSwitchPolicy{}
	}
	if out.States == nil {
		out.States = map[string]PolicyRuntimeState{}
	}
	s.autoSwitchCache = cloneAutoSwitchConfig(out)
	s.autoSwitchStamp = statFileStamp(path)
	s.autoSwitchCached = true
	return out, nil
}

func (s *Store) SaveAutoSwitch(cfg AutoSwitchConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	if cfg.ProbePort < 1024 || cfg.ProbePort > 65535 {
		cfg.ProbePort = DefaultAutoSwitchProbePort
	}
	if cfg.Policies == nil {
		cfg.Policies = []AutoSwitchPolicy{}
	}
	if cfg.States == nil {
		cfg.States = map[string]PolicyRuntimeState{}
	}
	path := filepath.Join(s.stateDir, "autoswitch.yaml")
	if err := writeYAMLAtomic(path, cfg, 0o600); err != nil {
		return err
	}
	s.autoSwitchCache = cloneAutoSwitchConfig(cfg)
	s.autoSwitchStamp = statFileStamp(path)
	s.autoSwitchCached = true
	return nil
}

func cloneAutoSwitchConfig(src AutoSwitchConfig) AutoSwitchConfig {
	out := AutoSwitchConfig{
		ProbePort: src.ProbePort,
		Policies:  append([]AutoSwitchPolicy{}, src.Policies...),
		States:    make(map[string]PolicyRuntimeState, len(src.States)),
	}
	if out.Policies == nil {
		out.Policies = []AutoSwitchPolicy{}
	}
	for k, st := range src.States {
		cp := st
		if len(st.Scores) > 0 {
			cp.Scores = append([]NodeEvaluation{}, st.Scores...)
		}
		out.States[k] = cp
	}
	return out
}
