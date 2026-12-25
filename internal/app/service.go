package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/audit"
	"github.com/gangz1o/clash4docker/internal/autoswitch"
	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/diagnostics"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netprobe"
	"github.com/gangz1o/clash4docker/internal/rulesets"
	"github.com/gangz1o/clash4docker/internal/scheduler"
	"github.com/gangz1o/clash4docker/internal/subscription"
)

const (
	DefaultInternalCtl = "127.0.0.1:19090"
)

type Options struct {
	ConfigDir   string
	GeodataDir  string
	HooksDir    string
	MihomoBin   string
	PIDFile     string
	InternalCtl string
}

type Overview struct {
	Version        string                  `json:"version"`
	Mode           config.AppMode          `json:"mode"`
	ReadOnly       bool                    `json:"readOnly"`
	Initialized    bool                    `json:"initialized"`
	AuthEnabled    bool                    `json:"authEnabled"`
	ActiveProfile  *config.Profile         `json:"activeProfile,omitempty"`
	Mihomo         mihomo.Status           `json:"mihomo"`
	Ports          EffectivePorts          `json:"ports"`
	Runtime        compiler.RuntimeSummary `json:"runtime"`
	Diagnostics    diagnostics.Report      `json:"diagnostics"`
	RemoteBackends []BackendSummary        `json:"remoteBackends"`
}

type EffectivePorts struct {
	HTTP  int `json:"http"`
	Socks int `json:"socks"`
	Mixed int `json:"mixed"`
}

type BackendSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Local bool   `json:"local"`
}

type SetupRequest struct {
	Secret        string `json:"secret"`
	ProfileName   string `json:"profileName"`
	ProfileType   string `json:"profileType"` // subscription | local
	SubURL        string `json:"subUrl"`
	SubCron       string `json:"subCron"`
	UserAgent     string `json:"userAgent"`
	ExternalProxy string `json:"externalProxy"`
	RawYAML       string `json:"rawYaml"`
	AllowLAN      bool   `json:"allowLan"`
	HTTPPort      int    `json:"httpPort"`
	SocksPort     int    `json:"socksPort"`
	MixedPort     int    `json:"mixedPort"`
}

type BackupBundle struct {
	ExportedAt time.Time                `json:"exportedAt"`
	Settings   config.Settings          `json:"settings"`
	Profiles   config.ProfilesState     `json:"profiles"`
	Overrides  config.Overrides         `json:"overrides"`
	AutoSwitch *config.AutoSwitchConfig `json:"autoSwitch,omitempty"`
}

type Service struct {
	opts           Options
	store          *config.Store
	compiler       *compiler.Compiler
	supervisor     *mihomo.Supervisor
	scheduler      *scheduler.Scheduler
	autoSwitch     *autoswitch.Engine
	ruleBrowser    *rulesets.Browser
	ruleInspector  *rulesets.ProviderInspector
	prober         *netprobe.Prober
	audit          *audit.Logger
	internalCtl    string
	internalSecret string
	legacyEnv      config.LegacyEnv
	readOnlySecret string

	opMu    sync.Mutex
	appMode config.AppMode
	version string

	coreMu           sync.Mutex
	activeBin        string
	coreReleaseCache *mihomo.ReleaseInfo
	coreCheckedAt    time.Time
}

func NewService(opts Options, appVersion string) (*Service, error) {
	if opts.InternalCtl == "" {
		opts.InternalCtl = DefaultInternalCtl
	}
	legacyEnv, err := config.ReadLegacyEnv()
	if err != nil {
		return nil, err
	}

	store := config.NewStore(opts.ConfigDir)
	if err := store.Init(); err != nil {
		return nil, err
	}

	logsDir := ""
	if !store.IsReadOnly() {
		logsDir = store.LogsDir()
	}
	auditLog := audit.NewLogger(logsDir)

	cacheDir := ""
	if !store.IsReadOnly() {
		cacheDir = store.StateDir()
	}
	internalSecret := randomToken(16)
	activeBin, initialCoreVer := resolveInitialMihomoBin(opts.MihomoBin, store)
	svc := &Service{
		opts:           opts,
		store:          store,
		compiler:       compiler.New(),
		scheduler:      scheduler.New(),
		ruleBrowser:    rulesets.NewBrowser(cacheDir),
		ruleInspector:  rulesets.NewProviderInspector(opts.ConfigDir, activeBin, filepath.SplitList(legacyEnv.SafePaths)),
		prober:         netprobe.NewProber(),
		audit:          auditLog,
		internalCtl:    opts.InternalCtl,
		internalSecret: internalSecret,
		legacyEnv:      legacyEnv,
		version:        appVersion,
		activeBin:      activeBin,
	}

	svc.supervisor = mihomo.NewSupervisor(mihomo.SupervisorConfig{
		BinaryPath:     activeBin,
		ConfigDir:      opts.ConfigDir,
		ConfigFile:     store.ConfigFile(),
		PIDFile:        opts.PIDFile,
		InternalCtl:    opts.InternalCtl,
		InternalSecret: internalSecret,
		SafePaths:      legacyEnv.SafePaths,
		OnEvent: func(level, msg string) {
			switch level {
			case "error":
				auditLog.Error("mihomo", msg)
			case "warn":
				auditLog.Warn("mihomo", msg)
			default:
				auditLog.Info("mihomo", msg)
			}
		},
	})
	if initialCoreVer != "" {
		svc.supervisor.SetKnownVersion(initialCoreVer)
	}
	svc.autoSwitch = autoswitch.NewEngine(store, svc.supervisor, svc.prober, auditLog)
	return svc, nil
}

func (s *Service) Store() *config.Store           { return s.store }
func (s *Service) Supervisor() *mihomo.Supervisor { return s.supervisor }
func (s *Service) Audit() *audit.Logger           { return s.audit }
func (s *Service) InternalCtl() string            { return s.internalCtl }
func (s *Service) InternalSecret() string         { return s.internalSecret }

func (s *Service) GetProxyIcons() (map[string]string, error) {
	return s.store.LoadProxyIcons()
}

func (s *Service) SetProxyIcon(name, icon string) (map[string]string, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return nil, errors.New("只读模式下无法写入服务端图标配置")
	}
	name = strings.TrimSpace(name)
	icon = strings.TrimSpace(icon)
	if name == "" {
		return nil, errors.New("节点或策略组名称不能为空")
	}
	if icon != "" {
		if err := validateProxyIconValue(icon); err != nil {
			return nil, err
		}
	}

	icons, err := s.store.LoadProxyIcons()
	if err != nil {
		return nil, err
	}
	if icon == "" {
		delete(icons, name)
	} else {
		icons[name] = icon
	}
	if err := s.store.SaveProxyIcons(icons); err != nil {
		return nil, err
	}
	return icons, nil
}

func validateProxyIconValue(icon string) error {
	switch {
	case strings.HasPrefix(icon, "flag:"):
		code := strings.TrimPrefix(icon, "flag:")
		if len(code) != 2 || code[0] < 'a' || code[0] > 'z' || code[1] < 'a' || code[1] > 'z' {
			return errors.New("国旗代码格式无效")
		}
		return nil
	case strings.HasPrefix(icon, "cat:"):
		cat := strings.TrimPrefix(icon, "cat:")
		if cat == "" || len(cat) > 32 {
			return errors.New("图标标识无效")
		}
		for _, r := range cat {
			if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
				return errors.New("图标标识包含非法字符")
			}
		}
		return nil
	case strings.HasPrefix(icon, "emoji:"):
		em := strings.TrimSpace(strings.TrimPrefix(icon, "emoji:"))
		if em == "" || len(em) > 32 {
			return errors.New("Emoji 长度无效")
		}
		return nil
	case strings.HasPrefix(icon, "url:"):
		raw := strings.TrimSpace(strings.TrimPrefix(icon, "url:"))
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("自定义图标链接仅支持有效的 http/https URL")
		}
		return nil
	default:
		return errors.New("不支持的图标值格式")
	}
}

func (s *Service) AppMode() config.AppMode {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	return s.appMode
}

func (s *Service) ActiveSecret() string {
	if s.store.IsReadOnly() {
		if s.legacyEnv.Secret != "" {
			return s.legacyEnv.Secret
		}
		return s.readOnlySecret
	}
	settings, err := s.store.LoadSettings()
	if err != nil {
		return s.legacyEnv.Secret
	}
	return settings.Secret
}

func (s *Service) Bootstrap(ctx context.Context) error {
	if !s.store.IsReadOnly() {
		s.installBundledGeodata()
	}

	if s.store.IsReadOnly() {
		s.appMode = config.AppModeReadOnly
		if !s.store.HasRuntimeConfig() {
			return fmt.Errorf("只读模式下未找到配置文件: %s", s.store.ConfigFile())
		}
		if raw, err := s.store.ReadRuntimeConfig(); err == nil {
			s.readOnlySecret = compiler.ExtractSecret(raw)
		}
		s.audit.Info("bootstrap", "检测到只读挂载，以只读兼容模式启动 Mihomo")
		return s.supervisor.Start(ctx)
	}

	if s.store.HasState() {
		return s.bootstrapFromState(ctx)
	}

	// First v3 boot in writable dir: check v2 env vars or existing config.yaml.
	if s.legacyEnv.SubURL != "" || s.store.HasRuntimeConfig() {
		return s.bootstrapMigrateV2(ctx)
	}

	// Pure zero-env v3 first boot: start control plane in setup wizard mode!
	s.appMode = config.AppModeSetup
	s.audit.Info("bootstrap", "首次零配置启动，等待在浏览器初始化向导中完成配置")
	s.scheduler.Start()
	s.autoSwitch.Start()
	return nil
}

func (s *Service) bootstrapFromState(ctx context.Context) error {
	settings, err := s.store.LoadSettings()
	if err != nil {
		return err
	}
	profiles, err := s.store.LoadProfiles()
	if err != nil {
		return err
	}
	if !settings.Initialized && !s.store.HasRuntimeConfig() && len(profiles.Items) == 0 {
		s.appMode = config.AppModeSetup
		s.scheduler.Start()
		s.autoSwitch.Start()
		return nil
	}

	s.appMode = config.AppModeManaged
	if s.store.HasRuntimeConfig() {
		if err := s.supervisor.Start(ctx); err != nil {
			s.audit.Error("bootstrap", "现有 config.yaml 启动失败: "+err.Error())
		} else {
			s.autoSwitch.RestorePersistedSelections(ctx)
		}
	} else if profiles.ActiveID != "" {
		if err := s.compileAndApplyActiveLocked(ctx, "启动恢复编译", false); err != nil {
			s.audit.Error("bootstrap", "启动编译激活配置失败: "+err.Error())
		} else {
			s.autoSwitch.RestorePersistedSelections(ctx)
		}
	}
	s.syncScheduler()
	s.scheduler.Start()
	s.autoSwitch.Start()
	return nil
}

func (s *Service) bootstrapMigrateV2(ctx context.Context) error {
	s.appMode = config.AppModeManaged
	settings := config.DefaultSettings()
	settings.Initialized = true
	if err := s.legacyEnv.ApplyToSettings(&settings); err != nil {
		return err
	}
	if !s.legacyEnv.HasAnyOverrides() {
		settings.LegacyEnvImported = false
	}

	profiles := config.ProfilesState{Items: []config.Profile{}}
	overrides := config.DefaultOverrides()

	if err := s.store.SaveSettings(settings); err != nil {
		return err
	}
	if err := s.store.SaveOverrides(overrides); err != nil {
		return err
	}

	if subProfile := s.legacyEnv.BuildInitialProfile(); subProfile != nil {
		profiles.ActiveID = subProfile.ID
		profiles.Items = append(profiles.Items, *subProfile)
		if err := s.store.SaveProfiles(profiles); err != nil {
			return err
		}
		if err := s.bootstrapLegacySubscription(ctx, subProfile.ID); err != nil {
			return err
		}
	} else if s.store.HasRuntimeConfig() {
		raw, err := s.store.ReadRuntimeConfig()
		if err != nil {
			return err
		}
		if settings.Secret == "" {
			if extracted := compiler.ExtractSecret(raw); extracted != "" {
				settings.Secret = extracted
				_ = s.store.SaveSettings(settings)
			}
		}
		p := config.Profile{
			ID:         "local-default",
			Name:       "本地配置",
			Type:       config.ProfileTypeLocal,
			UpdatedAt:  time.Now().UTC(),
			LastStatus: "ok",
			SizeBytes:  int64(len(raw)),
		}
		profiles.ActiveID = p.ID
		profiles.Items = []config.Profile{p}
		_ = s.store.WriteProfileContent(p.ID, raw)
		_ = s.store.SaveProfiles(profiles)

		if s.legacyEnv.HasAnyOverrides() {
			if err := s.compileAndApplyActiveLocked(ctx, "v2 本地配置导入", false); err != nil {
				return err
			}
		} else {
			if err := s.supervisor.Start(ctx); err != nil {
				return err
			}
		}
		s.audit.Info("bootstrap", "已自动导入现有本地 config.yaml")
	}

	s.syncScheduler()
	s.scheduler.Start()
	s.autoSwitch.Start()
	return nil
}

func (s *Service) bootstrapLegacySubscription(ctx context.Context, profileID string) error {
	hadExisting := s.store.HasRuntimeConfig()
	var existingBackup []byte
	if hadExisting {
		existingBackup, _ = s.store.ReadRuntimeConfig()
	}

	// 1. Try direct fetch first.
	if err := s.RefreshProfile(ctx, profileID, config.ProxyStrategyDirect); err == nil {
		s.audit.Info("bootstrap", "已通过直连导入 v2 订阅并启动 Mihomo")
		return nil
	} else {
		s.audit.Warn("bootstrap", "首次直连拉取订阅失败: "+err.Error())
	}

	// 2. If existing config.yaml exists, start it first then try local proxy update.
	if hadExisting && len(existingBackup) > 0 {
		_ = s.store.WriteRuntimeConfig(existingBackup)
		if err := s.supervisor.Start(ctx); err == nil {
			s.audit.Warn("bootstrap", "直连不可用，已先用现有本地配置启动，后台尝试走本地代理更新订阅")
			go func() {
				time.Sleep(2 * time.Second)
				bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				_ = s.RefreshProfile(bgCtx, profileID, config.ProxyStrategyLocal)
			}()
			return nil
		}
	}

	// 3. Fallback to external DOWNLOAD_PROXY if configured.
	if s.legacyEnv.DownloadProxy != "" {
		if err := s.RefreshProfile(ctx, profileID, config.ProxyStrategyExternal); err == nil {
			s.audit.Info("bootstrap", "已通过 DOWNLOAD_PROXY 导入订阅并启动 Mihomo")
			return nil
		}
	}

	// Keep glashd alive so user can fix subscription in browser UI instead of crash-looping.
	s.audit.Error("bootstrap", "首次订阅拉取均未成功，已保持管理面板在线供手动修复")
	return nil
}

func (s *Service) Shutdown() {
	s.autoSwitch.Stop()
	s.scheduler.Stop()
	_ = s.supervisor.Stop()
}

func (s *Service) GetOverview() Overview {
	settings, _ := s.store.LoadSettings()
	profiles, _ := s.store.LoadProfiles()
	var active *config.Profile
	for i := range profiles.Items {
		if profiles.Items[i].ID == profiles.ActiveID {
			p := profiles.Items[i]
			active = &p
			break
		}
	}

	ports := EffectivePorts{HTTP: 7890, Socks: 7891, Mixed: 7892}
	var rtSummary compiler.RuntimeSummary
	if raw, err := s.store.ReadRuntimeConfig(); err == nil {
		h, sk, m := compiler.ExtractProxyPorts(raw)
		if h > 0 {
			ports.HTTP = h
		}
		if sk > 0 {
			ports.Socks = sk
		}
		if m > 0 {
			ports.Mixed = m
		}
		rtSummary = compiler.ExtractRuntimeSummary(raw)
	}

	backends := make([]BackendSummary, 0, len(settings.RemoteBackends)+1)
	backends = append(backends, BackendSummary{
		ID:    "local",
		Name:  "本机 Mihomo",
		URL:   "local",
		Local: true,
	})
	for _, b := range settings.RemoteBackends {
		backends = append(backends, BackendSummary{
			ID:   b.ID,
			Name: b.Name,
			URL:  b.URL,
		})
	}

	mihomoStatus := s.supervisor.Status()
	mihomoStatus.Variant = mihomo.DetectCoreVariant(mihomoStatus.Version, os.Getenv("GLASH_CORE_VARIANT"))

	return Overview{
		Version:        s.version,
		Mode:           s.AppMode(),
		ReadOnly:       s.store.IsReadOnly(),
		Initialized:    s.store.IsReadOnly() || settings.Initialized,
		AuthEnabled:    s.ActiveSecret() != "",
		ActiveProfile:  active,
		Mihomo:         mihomoStatus,
		Ports:          ports,
		Runtime:        rtSummary,
		Diagnostics:    diagnostics.Probe(s.opts.ConfigDir, s.opts.HooksDir, s.store.IsReadOnly()),
		RemoteBackends: backends,
	}
}

func (s *Service) CompleteSetup(ctx context.Context, req SetupRequest) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("配置目录为只读，无法执行初始化")
	}
	if err := scheduler.ValidateCron(req.SubCron); err != nil {
		return err
	}

	settings, _ := s.store.LoadSettings()
	settings.Secret = strings.TrimSpace(req.Secret)
	settings.General.AllowLAN = config.BoolPtr(req.AllowLAN)
	if req.HTTPPort > 0 {
		settings.Ports.HTTPPort = req.HTTPPort
	}
	if req.SocksPort > 0 {
		settings.Ports.SocksPort = req.SocksPort
	}
	if req.MixedPort > 0 {
		settings.Ports.MixedPort = req.MixedPort
	}

	pType := config.ProfileType(req.ProfileType)
	if pType != config.ProfileTypeLocal {
		pType = config.ProfileTypeSubscription
	}
	name := strings.TrimSpace(req.ProfileName)
	if name == "" {
		if pType == config.ProfileTypeSubscription {
			name = "默认订阅"
		} else {
			name = "本地配置"
		}
	}

	profile := config.Profile{
		ID:            config.NewID("prof"),
		Name:          name,
		Type:          pType,
		URL:           strings.TrimSpace(req.SubURL),
		Cron:          strings.TrimSpace(req.SubCron),
		UserAgent:     strings.TrimSpace(req.UserAgent),
		ProxyStrategy: config.ProxyStrategyAuto,
		ExternalProxy: strings.TrimSpace(req.ExternalProxy),
	}

	var rawYAML []byte
	if pType == config.ProfileTypeSubscription {
		res, err := subscription.Fetch(ctx, subscription.FetchOptions{
			URL:       profile.URL,
			UserAgent: profile.UserAgent,
			ProxyURL:  profile.ExternalProxy,
		})
		if err != nil {
			return err
		}
		rawYAML = res.Body
		profile.UserInfo = res.UserInfo
	} else {
		rawYAML = []byte(req.RawYAML)
		if err := compiler.ValidateSource(rawYAML); err != nil {
			return err
		}
	}

	overrides, _ := s.store.LoadOverrides()
	compiled, err := s.compileBytes(ctx, rawYAML, settings, overrides, pType == config.ProfileTypeSubscription)
	if err != nil {
		return err
	}

	profile.UpdatedAt = time.Now().UTC()
	profile.LastStatus = "ok"
	profile.SizeBytes = int64(len(rawYAML))
	settings.Initialized = true

	if err := s.store.WriteProfileContent(profile.ID, rawYAML); err != nil {
		return err
	}
	if err := s.store.SaveSettings(settings); err != nil {
		return err
	}
	if err := s.store.SaveProfiles(config.ProfilesState{
		ActiveID: profile.ID,
		Items:    []config.Profile{profile},
	}); err != nil {
		return err
	}
	if err := s.applyCompiledConfigLocked(ctx, compiled, "初始化向导配置"); err != nil {
		return err
	}

	s.appMode = config.AppModeManaged
	s.syncScheduler()
	s.audit.Info("setup", fmt.Sprintf("初始化完成，已激活配置「%s」", profile.Name))
	return nil
}

func (s *Service) UpdateSettings(ctx context.Context, next config.Settings) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法修改设置")
	}
	if err := scheduler.ValidateCron(next.Geodata.AutoUpdateCron); err != nil {
		return err
	}
	if next.General.Mode != "" && next.General.Mode != "rule" && next.General.Mode != "global" && next.General.Mode != "direct" {
		return errors.New("运行模式仅支持 rule、global 或 direct")
	}
	for _, entry := range next.Authentication {
		colon := strings.IndexByte(entry, ':')
		if colon <= 0 || colon == len(entry)-1 {
			return errors.New("代理认证格式必须为 username:password")
		}
	}
	for i := range next.RemoteBackends {
		b := &next.RemoteBackends[i]
		if b.ID == "" {
			b.ID = config.NewID("node")
		}
		u, err := url.Parse(strings.TrimSpace(b.URL))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("远端后端 %q 地址无效", b.Name)
		}
		b.URL = strings.TrimRight(u.String(), "/")
	}

	prev, _ := s.store.LoadSettings()
	next.Initialized = prev.Initialized
	next.LegacyEnvImported = prev.LegacyEnvImported
	if err := s.store.SaveSettings(next); err != nil {
		return err
	}

	profiles, _ := s.store.LoadProfiles()
	if profiles.ActiveID != "" {
		if err := s.compileAndApplyActiveLocked(ctx, "更新全局设置", false); err != nil {
			_ = s.store.SaveSettings(prev)
			return err
		}
	}

	s.syncScheduler()
	s.audit.Info("settings", "全局设置已保存并热重载生效")
	return nil
}

func (s *Service) UpdateOverrides(ctx context.Context, next config.Overrides) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法修改覆写规则")
	}
	for i := range next.PrependRules {
		if next.PrependRules[i].ID == "" {
			next.PrependRules[i].ID = config.NewID("rule")
		}
	}
	for i := range next.RuleSets {
		if next.RuleSets[i].ID == "" {
			next.RuleSets[i].ID = config.NewID("rs")
		}
	}

	prev, _ := s.store.LoadOverrides()
	// Preserve proxy/group overrides managed by inventory endpoints when rules UI saves Overrides.
	if next.ProxyPatches == nil {
		next.ProxyPatches = prev.ProxyPatches
	}
	if next.DeletedProxies == nil {
		next.DeletedProxies = prev.DeletedProxies
	}
	if next.GroupPatches == nil {
		next.GroupPatches = prev.GroupPatches
	}
	if next.DeletedGroups == nil {
		next.DeletedGroups = prev.DeletedGroups
	}
	if err := s.store.SaveOverrides(next); err != nil {
		return err
	}
	profiles, _ := s.store.LoadProfiles()
	if profiles.ActiveID != "" {
		if err := s.compileAndApplyActiveLocked(ctx, "更新规则与覆写", false); err != nil {
			_ = s.store.SaveOverrides(prev)
			return err
		}
	}
	s.audit.Info("overrides", "规则与 YAML 覆写已保存并热重载生效")
	return nil
}

func (s *Service) PreviewOverrides(ctx context.Context, candidate config.Overrides, dryRunValidate bool) ([]byte, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	settings, _ := s.store.LoadSettings()
	profiles, _ := s.store.LoadProfiles()
	if profiles.ActiveID == "" {
		return nil, errors.New("当前没有激活的配置源")
	}
	raw, err := s.store.ReadProfileContent(profiles.ActiveID)
	if err != nil {
		return nil, err
	}
	opts := s.compilerOptions(false)
	opts.SkipMihomoTest = !dryRunValidate
	return s.compiler.Compile(ctx, raw, settings, candidate, opts)
}

func (s *Service) SaveProfile(ctx context.Context, p config.Profile, rawYAML string, activate bool) (config.Profile, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return config.Profile{}, errors.New("只读模式下无法管理配置源")
	}
	if err := scheduler.ValidateCron(p.Cron); err != nil {
		return config.Profile{}, err
	}

	state, _ := s.store.LoadProfiles()
	if p.ID == "" {
		p.ID = config.NewID("prof")
	}
	if p.Type == "" {
		p.Type = config.ProfileTypeSubscription
	}
	if p.Name == "" {
		p.Name = "未命名配置"
	}
	if p.Type == config.ProfileTypeSubscription && p.UserAgent == "" {
		p.UserAgent = "clash.meta"
	}
	if p.ProxyStrategy == "" {
		p.ProxyStrategy = config.ProxyStrategyAuto
	}

	if p.Type == config.ProfileTypeLocal && strings.TrimSpace(rawYAML) != "" {
		content := []byte(rawYAML)
		if err := compiler.ValidateSource(content); err != nil {
			return config.Profile{}, err
		}
		if err := s.store.WriteProfileContent(p.ID, content); err != nil {
			return config.Profile{}, err
		}
		p.UpdatedAt = time.Now().UTC()
		p.LastStatus = "ok"
		p.LastError = ""
		p.SizeBytes = int64(len(content))
	}

	found := false
	for i := range state.Items {
		if state.Items[i].ID == p.ID {
			// Preserve runtime telemetry fields when editing metadata.
			if p.Type == config.ProfileTypeSubscription {
				p.UpdatedAt = state.Items[i].UpdatedAt
				p.LastStatus = state.Items[i].LastStatus
				p.LastError = state.Items[i].LastError
				p.SizeBytes = state.Items[i].SizeBytes
				p.UserInfo = state.Items[i].UserInfo
			}
			state.Items[i] = p
			found = true
			break
		}
	}
	if !found {
		state.Items = append(state.Items, p)
	}
	if activate || state.ActiveID == "" {
		state.ActiveID = p.ID
	}
	if err := s.store.SaveProfiles(state); err != nil {
		return config.Profile{}, err
	}

	// Fetch immediately if it's a brand-new subscription without cached content yet.
	if p.Type == config.ProfileTypeSubscription {
		if _, err := s.store.ReadProfileContent(p.ID); err != nil {
			s.opMu.Unlock()
			fetchErr := s.RefreshProfile(ctx, p.ID, p.ProxyStrategy)
			s.opMu.Lock()
			if fetchErr != nil {
				return p, fetchErr
			}
			s.syncScheduler()
			return s.findProfileCopy(p.ID), nil
		}
	}

	if state.ActiveID == p.ID {
		if err := s.compileAndApplyActiveLocked(ctx, "保存并激活配置源: "+p.Name, false); err != nil {
			return config.Profile{}, err
		}
	}
	s.syncScheduler()
	s.audit.Info("profile", fmt.Sprintf("配置源「%s」已保存", p.Name))
	return p, nil
}

func (s *Service) DeleteProfile(id string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法删除配置源")
	}
	state, _ := s.store.LoadProfiles()
	if state.ActiveID == id {
		return errors.New("不能删除当前正在激活的配置源，请先切换到其他配置")
	}
	next := make([]config.Profile, 0, len(state.Items))
	for _, item := range state.Items {
		if item.ID != id {
			next = append(next, item)
		}
	}
	state.Items = next
	if err := s.store.SaveProfiles(state); err != nil {
		return err
	}
	_ = s.store.DeleteProfileContent(id)
	s.syncScheduler()
	s.audit.Info("profile", "已删除配置源 "+id)
	return nil
}

func (s *Service) ActivateProfile(ctx context.Context, id string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法切换配置源")
	}
	state, _ := s.store.LoadProfiles()
	prevActive := state.ActiveID
	found := false
	for _, item := range state.Items {
		if item.ID == id {
			found = true
			break
		}
	}
	if !found {
		return errors.New("配置源不存在")
	}
	state.ActiveID = id
	if err := s.store.SaveProfiles(state); err != nil {
		return err
	}
	if err := s.compileAndApplyActiveLocked(ctx, "切换配置源", false); err != nil {
		state.ActiveID = prevActive
		_ = s.store.SaveProfiles(state)
		return err
	}
	s.audit.Info("profile", "已切换激活配置源: "+id)
	return nil
}

func (s *Service) RefreshProfile(ctx context.Context, id string, overrideStrategy config.ProxyStrategy) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法更新订阅")
	}
	state, err := s.store.LoadProfiles()
	if err != nil {
		return err
	}
	idx := -1
	for i := range state.Items {
		if state.Items[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("配置源不存在")
	}
	p := state.Items[idx]
	if p.Type != config.ProfileTypeSubscription {
		return errors.New("本地配置不支持远程拉取")
	}

	strategy := p.ProxyStrategy
	if overrideStrategy != "" {
		strategy = overrideStrategy
	}
	if strategy == "" {
		strategy = config.ProxyStrategyAuto
	}

	res, err := s.fetchWithStrategy(ctx, p, strategy)
	if err != nil {
		state.Items[idx].LastStatus = "error"
		state.Items[idx].LastError = err.Error()
		_ = s.store.SaveProfiles(state)
		s.audit.Error("subscription", fmt.Sprintf("订阅「%s」更新失败: %v", p.Name, err))
		return err
	}

	settings, _ := s.store.LoadSettings()
	overrides, _ := s.store.LoadOverrides()
	compiled, err := s.compileBytes(ctx, res.Body, settings, overrides, true)
	if err != nil {
		state.Items[idx].LastStatus = "error"
		state.Items[idx].LastError = err.Error()
		_ = s.store.SaveProfiles(state)
		s.audit.Error("subscription", fmt.Sprintf("订阅「%s」校验失败，保留旧配置: %v", p.Name, err))
		return err
	}

	if err := s.store.WriteProfileContent(p.ID, res.Body); err != nil {
		return err
	}
	if state.ActiveID == p.ID {
		if err := s.applyCompiledConfigLocked(ctx, compiled, "订阅更新: "+p.Name); err != nil {
			state.Items[idx].LastStatus = "error"
			state.Items[idx].LastError = err.Error()
			_ = s.store.SaveProfiles(state)
			return err
		}
	}

	state.Items[idx].UpdatedAt = time.Now().UTC()
	state.Items[idx].LastStatus = "ok"
	state.Items[idx].LastError = ""
	state.Items[idx].SizeBytes = int64(len(res.Body))
	if res.UserInfo != nil {
		state.Items[idx].UserInfo = res.UserInfo
	}
	_ = s.store.SaveProfiles(state)
	s.audit.Info("subscription", fmt.Sprintf("订阅「%s」更新并热重载成功 (%d bytes)", p.Name, len(res.Body)))
	return nil
}

func (s *Service) RollbackSnapshot(ctx context.Context, snapshotID string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法回滚")
	}
	content, err := s.store.ReadSnapshot(snapshotID)
	if err != nil {
		return fmt.Errorf("读取快照失败: %w", err)
	}
	if err := compiler.ValidateBytesWithMihomo(ctx, s.activeMihomoBin(), s.opts.ConfigDir, content, s.legacyEnv.SafePaths); err != nil {
		return err
	}
	if err := s.applyCompiledConfigLocked(ctx, content, "回滚快照 "+snapshotID); err != nil {
		return err
	}
	s.audit.Warn("snapshot", "已回滚配置到快照 "+snapshotID)
	return nil
}

func (s *Service) UpdateGeodata(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法更新 GeoData")
	}

	files := map[string]string{
		"geoip.metadb": "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb",
		"geosite.dat":  "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geosite.dat",
		"country.mmdb": "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb",
	}
	if s.coreVariant(ctx) == mihomo.CoreVariantSmart || s.hasSmartModel() {
		files["Model.bin"] = mihomo.SmartModelDownloadURL
	}

	transport := &http.Transport{Proxy: nil}
	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if parsed, err := url.Parse(proxyURL); err == nil {
				transport.Proxy = http.ProxyURL(parsed)
			}
		}
	}
	client := &http.Client{Transport: transport, Timeout: 2 * time.Minute}

	for name, dlURL := range files {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("下载 %s 失败: %w", name, err)
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 128*1024*1024))
		_ = resp.Body.Close()
		if readErr != nil || resp.StatusCode >= 400 || len(data) < 1024 {
			return fmt.Errorf("下载 %s 失败 (HTTP %d)", name, resp.StatusCode)
		}
		if err := config.WriteFileAtomic(filepath.Join(s.opts.ConfigDir, name), data, 0o644); err != nil {
			return err
		}
	}

	settings, _ := s.store.LoadSettings()
	settings.Geodata.LastUpdatedAt = time.Now().UTC()
	_ = s.store.SaveSettings(settings)
	s.audit.Info("geodata", "GeoIP / GeoSite / Country.mmdb 已更新")
	return nil
}

func (s *Service) ExportBackup() (BackupBundle, error) {
	settings, err := s.store.LoadSettings()
	if err != nil {
		return BackupBundle{}, err
	}
	profiles, err := s.store.LoadProfiles()
	if err != nil {
		return BackupBundle{}, err
	}
	overrides, err := s.store.LoadOverrides()
	if err != nil {
		return BackupBundle{}, err
	}
	asCfg, _ := s.store.LoadAutoSwitch()
	return BackupBundle{
		ExportedAt: time.Now().UTC(),
		Settings:   settings,
		Profiles:   profiles,
		Overrides:  overrides,
		AutoSwitch: &asCfg,
	}, nil
}

func (s *Service) ImportBackup(ctx context.Context, bundle BackupBundle) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法导入备份")
	}
	if err := s.store.SaveSettings(bundle.Settings); err != nil {
		return err
	}
	if err := s.store.SaveProfiles(bundle.Profiles); err != nil {
		return err
	}
	if err := s.store.SaveOverrides(bundle.Overrides); err != nil {
		return err
	}
	if bundle.AutoSwitch != nil {
		if err := s.store.SaveAutoSwitch(*bundle.AutoSwitch); err != nil {
			return err
		}
	}
	s.syncScheduler()
	s.audit.Info("backup", "已导入控制面配置备份")
	if bundle.Profiles.ActiveID != "" {
		if _, err := s.store.ReadProfileContent(bundle.Profiles.ActiveID); err == nil {
			return s.compileAndApplyActiveLocked(ctx, "导入备份应用配置", false)
		}
	}
	return nil
}

func (s *Service) fetchWithStrategy(ctx context.Context, p config.Profile, strategy config.ProxyStrategy) (subscription.FetchResult, error) {
	opts := subscription.FetchOptions{
		URL:       p.URL,
		UserAgent: p.UserAgent,
		Retries:   2,
	}

	switch strategy {
	case config.ProxyStrategyDirect:
		return subscription.Fetch(ctx, opts)
	case config.ProxyStrategyLocal:
		opts.ProxyURL = s.localHTTPProxyURL()
		return subscription.Fetch(ctx, opts)
	case config.ProxyStrategyExternal:
		if p.ExternalProxy == "" {
			return subscription.FetchResult{}, errors.New("未配置外部下载代理")
		}
		opts.ProxyURL = p.ExternalProxy
		return subscription.Fetch(ctx, opts)
	default: // auto: prefer local running Mihomo proxy -> direct -> external proxy
		if s.supervisor.Status().Running {
			if localProxy := s.localHTTPProxyURL(); localProxy != "" {
				tryLocal := opts
				tryLocal.ProxyURL = localProxy
				if res, err := subscription.Fetch(ctx, tryLocal); err == nil {
					return res, nil
				}
			}
		}
		if res, err := subscription.Fetch(ctx, opts); err == nil {
			return res, nil
		} else if p.ExternalProxy != "" {
			tryExt := opts
			tryExt.ProxyURL = p.ExternalProxy
			return subscription.Fetch(ctx, tryExt)
		} else {
			return subscription.FetchResult{}, err
		}
	}
}

func (s *Service) compileAndApplyActiveLocked(ctx context.Context, reason string, runHooks bool) error {
	settings, err := s.store.LoadSettings()
	if err != nil {
		return err
	}
	profiles, err := s.store.LoadProfiles()
	if err != nil {
		return err
	}
	overrides, err := s.store.LoadOverrides()
	if err != nil {
		return err
	}
	if profiles.ActiveID == "" {
		return errors.New("没有可编译的激活配置源")
	}
	raw, err := s.store.ReadProfileContent(profiles.ActiveID)
	if err != nil {
		return fmt.Errorf("读取配置源内容失败: %w", err)
	}
	compiled, err := s.compileBytes(ctx, raw, settings, overrides, runHooks)
	if err != nil {
		return err
	}
	return s.applyCompiledConfigLocked(ctx, compiled, reason)
}

func (s *Service) compileBytes(ctx context.Context, raw []byte, settings config.Settings, overrides config.Overrides, runHooks bool) ([]byte, error) {
	return s.compiler.Compile(ctx, raw, settings, overrides, s.compilerOptions(runHooks))
}

func (s *Service) compilerOptions(runHooks bool) compiler.Options {
	enableProbe := false
	probePort := config.DefaultAutoSwitchProbePort
	if !s.store.IsReadOnly() {
		if asCfg, err := s.store.LoadAutoSwitch(); err == nil {
			enableProbe = asCfg.HasEnabledRiskPolicy()
			probePort = asCfg.EffectiveProbePort()
		}
	}
	return compiler.Options{
		EnsureDefaults:      true,
		RunHooks:            runHooks,
		HooksDir:            s.opts.HooksDir,
		InternalCtl:         s.internalCtl,
		InternalSecret:      s.internalSecret,
		MihomoBin:           s.activeMihomoBin(),
		ConfigDir:           s.opts.ConfigDir,
		SafePaths:           s.legacyEnv.SafePaths,
		EnableProbeListener: enableProbe,
		ProbePort:           probePort,
	}
}

func (s *Service) applyCompiledConfigLocked(ctx context.Context, compiled []byte, reason string) error {
	var prev []byte
	hadPrev := s.store.HasRuntimeConfig()
	if hadPrev {
		prev, _ = s.store.ReadRuntimeConfig()
		if len(prev) > 0 {
			_, _ = s.store.SaveSnapshot(reason, prev)
		}
	}

	if err := s.store.WriteRuntimeConfig(compiled); err != nil {
		return err
	}

	if !s.supervisor.Status().Running {
		if err := s.supervisor.Start(ctx); err != nil {
			if hadPrev && len(prev) > 0 {
				_ = s.store.WriteRuntimeConfig(prev)
			}
			return err
		}
		return nil
	}

	if err := s.supervisor.Reload(ctx); err != nil {
		s.audit.Error("reload", fmt.Sprintf("热重载失败，正在自动回滚旧配置: %v", err))
		if hadPrev && len(prev) > 0 {
			_ = s.store.WriteRuntimeConfig(prev)
			if rbErr := s.supervisor.Reload(ctx); rbErr != nil {
				s.audit.Error("reload", fmt.Sprintf("旧配置补偿热重载失败: %v", rbErr))
			}
		}
		return fmt.Errorf("Mihomo 热重载失败（已恢复旧配置）: %w", err)
	}
	s.prober.InvalidateCache()
	return nil
}

func (s *Service) StartMihomo(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.supervisor.Status().Running {
		return nil
	}
	if !s.store.HasRuntimeConfig() {
		if s.store.IsReadOnly() {
			return errors.New("只读模式下未找到可启动的 config.yaml")
		}
		profiles, _ := s.store.LoadProfiles()
		if profiles.ActiveID == "" {
			return errors.New("尚未激活配置源，请先在订阅页启用配置")
		}
		if err := s.compileAndApplyActiveLocked(ctx, "启动代理服务", false); err != nil {
			return err
		}
		s.prober.InvalidateCache()
		s.audit.Info("mihomo", "已手动开启代理服务")
		return nil
	}
	if err := s.supervisor.Start(ctx); err != nil {
		return err
	}
	s.prober.InvalidateCache()
	s.audit.Info("mihomo", "已手动开启代理服务")
	return nil
}

func (s *Service) StopMihomo() error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if !s.supervisor.Status().Running {
		return nil
	}
	if err := s.supervisor.Stop(); err != nil {
		return err
	}
	s.prober.InvalidateCache()
	s.audit.Info("mihomo", "已手动关闭代理服务")
	return nil
}

func (s *Service) RestartMihomo(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if err := s.supervisor.Restart(ctx); err != nil {
		return err
	}
	s.prober.InvalidateCache()
	s.audit.Info("mihomo", "已重启 Mihomo 内核")
	return nil
}

func (s *Service) GetAutoSwitchStatus() (autoswitch.StatusSnapshot, error) {
	return s.autoSwitch.Status()
}

func (s *Service) SaveAutoSwitchPolicy(ctx context.Context, policy config.AutoSwitchPolicy) (config.AutoSwitchPolicy, autoswitch.StatusSnapshot, error) {
	saved, probeChanged, err := s.autoSwitch.SavePolicy(policy)
	if err != nil {
		return config.AutoSwitchPolicy{}, autoswitch.StatusSnapshot{}, err
	}
	if probeChanged {
		s.opMu.Lock()
		profiles, _ := s.store.LoadProfiles()
		if profiles.ActiveID != "" {
			if err := s.compileAndApplyActiveLocked(ctx, "更新智能选路探测通道", false); err != nil {
				s.opMu.Unlock()
				return saved, autoswitch.StatusSnapshot{}, fmt.Errorf("策略已保存，但重载探测通道失败: %w", err)
			}
		}
		s.opMu.Unlock()
	}
	s.audit.Info("autoswitch", fmt.Sprintf("智能选路策略「%s」已保存（目标组：%s）", saved.Name, saved.Group))
	st, err := s.autoSwitch.Status()
	return saved, st, err
}

func (s *Service) DeleteAutoSwitchPolicy(ctx context.Context, policyID string) (autoswitch.StatusSnapshot, error) {
	probeChanged, err := s.autoSwitch.DeletePolicy(policyID)
	if err != nil {
		return autoswitch.StatusSnapshot{}, err
	}
	if probeChanged {
		s.opMu.Lock()
		profiles, _ := s.store.LoadProfiles()
		if profiles.ActiveID != "" {
			_ = s.compileAndApplyActiveLocked(ctx, "移除智能选路探测通道", false)
		}
		s.opMu.Unlock()
	}
	s.audit.Info("autoswitch", "已删除智能选路策略 "+policyID)
	return s.autoSwitch.Status()
}

func (s *Service) RunAutoSwitchPolicy(ctx context.Context, policyID string, dryRun bool) (autoswitch.RunResult, error) {
	return s.autoSwitch.RunPolicy(ctx, policyID, dryRun)
}

func (s *Service) ProbeEgress(ctx context.Context, force bool) netprobe.EgressReport {
	running := s.supervisor.Status().Running
	proxyURL := ""
	if running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.prober.ProbeEgress(ctx, proxyURL, running, force)
}

func (s *Service) ProbeConnectivity(ctx context.Context, force bool) netprobe.ConnectivityReport {
	running := s.supervisor.Status().Running
	proxyURL := ""
	if running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.prober.ProbeConnectivity(ctx, proxyURL, running, force)
}

func (s *Service) ProbePurity(ctx context.Context, ip string, force bool) netprobe.PurityReport {
	running := s.supervisor.Status().Running
	proxyURL := ""
	if running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.prober.ProbePurity(ctx, ip, proxyURL, running, force)
}

func (s *Service) localHTTPProxyURL() string {
	port := 7890
	var authUser, authPass string
	var hasAuth bool
	if raw, err := s.store.ReadRuntimeConfig(); err == nil {
		h, _, m := compiler.ExtractProxyPorts(raw)
		if h > 0 {
			port = h
		} else if m > 0 {
			port = m
		}
		authUser, authPass, hasAuth = compiler.ExtractFirstAuth(raw)
	}
	u := &url.URL{
		Scheme: "http",
		Host:   fmt.Sprintf("127.0.0.1:%d", port),
	}
	if hasAuth {
		u.User = url.UserPassword(authUser, authPass)
	}
	return u.String()
}

func (s *Service) syncScheduler() {
	if s.store.IsReadOnly() {
		return
	}
	profiles, _ := s.store.LoadProfiles()
	settings, _ := s.store.LoadSettings()
	s.scheduler.Sync(
		profiles.Items,
		settings.Geodata.AutoUpdateCron,
		func(profileID string) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			_ = s.RefreshProfile(ctx, profileID, "")
		},
		func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			_ = s.UpdateGeodata(ctx)
		},
	)
}

func (s *Service) findProfileCopy(id string) config.Profile {
	state, _ := s.store.LoadProfiles()
	for _, item := range state.Items {
		if item.ID == id {
			return item
		}
	}
	return config.Profile{}
}

func (s *Service) installBundledGeodata() {
	if s.opts.GeodataDir == "" {
		return
	}
	entries, err := os.ReadDir(s.opts.GeodataDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		target := filepath.Join(s.opts.ConfigDir, entry.Name())
		if _, err := os.Stat(target); err == nil {
			continue
		}
		if data, err := os.ReadFile(filepath.Join(s.opts.GeodataDir, entry.Name())); err == nil {
			_ = config.WriteFileAtomic(target, data, 0o644)
		}
	}
}

func randomToken(nBytes int) string {
	buf := make([]byte, nBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
