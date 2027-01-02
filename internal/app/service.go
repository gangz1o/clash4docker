package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gangz1o/clash4docker/internal/audit"
	"github.com/gangz1o/clash4docker/internal/autoswitch"
	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/diagnostics"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netprobe"
	"github.com/gangz1o/clash4docker/internal/netutil"
	"github.com/gangz1o/clash4docker/internal/notify"
	"github.com/gangz1o/clash4docker/internal/plugins"
	"github.com/gangz1o/clash4docker/internal/relay"
	"github.com/gangz1o/clash4docker/internal/rulesets"
	"github.com/gangz1o/clash4docker/internal/scheduler"
	"github.com/gangz1o/clash4docker/internal/selfupdate"
	"github.com/gangz1o/clash4docker/internal/telemetry"
)

const (
	DefaultInternalCtl = "127.0.0.1:19090"
	diagCacheTTL       = 30 * time.Second
)

type Options struct {
	ConfigDir              string
	GeodataDir             string
	HooksDir               string
	MihomoBin              string
	PIDFile                string
	InternalCtl            string
	OpenWrtProxyMode       string
	RoutingMark            int
	ForceRedirPort         int
	ForceTProxyPort        int
	ForceTUNDevice         string
	DisableTUNAutoRedirect bool
	TUNRouteExcludeCIDRs   []string
	SymlinkGeodata         bool
	EnsureDNSListen        string
	LifecycleHook          string
	UpdateDownloadDir      string
	AndroidSandbox         bool
	AndroidSystemDNS       []string
	AndroidPrivateDNSHost  string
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

type HealthReport struct {
	Healthy       bool           `json:"healthy"`
	Mode          config.AppMode `json:"mode"`
	MihomoRunning bool           `json:"mihomoRunning"`
	ManualStopped bool           `json:"manualStopped"`
	Reason        string         `json:"reason,omitempty"`
}

type EffectivePorts struct {
	HTTP   int `json:"http"`
	Socks  int `json:"socks"`
	Mixed  int `json:"mixed"`
	Redir  int `json:"redir,omitempty"`
	TProxy int `json:"tproxy,omitempty"`
}

type BackendSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Local bool   `json:"local"`
}

type SetupRequest struct {
	Skip          bool   `json:"skip"`
	Secret        string `json:"secret"`
	ProfileName   string `json:"profileName"`
	ProfileType   string `json:"profileType"` // subscription | local
	SubURL        string `json:"subUrl"`
	SubCron       string `json:"subCron"`
	UserAgent     string `json:"userAgent"`
	ExternalProxy string `json:"externalProxy"`
	RawYAML       string `json:"rawYaml"`
	AllowLAN      *bool  `json:"allowLan,omitempty"`
	HTTPPort      int    `json:"httpPort"`
	SocksPort     int    `json:"socksPort"`
	MixedPort     int    `json:"mixedPort"`
}

type BackupBundle struct {
	SchemaVersion    int                         `json:"schemaVersion,omitempty"` // 2 = full portable backup
	ExportedAt       time.Time                   `json:"exportedAt"`
	Settings         config.Settings             `json:"settings"`
	Profiles         config.ProfilesState        `json:"profiles"`
	Overrides        config.Overrides            `json:"overrides"`
	ProfileContents  map[string]string           `json:"profileContents,omitempty"`
	ProfileOverrides map[string]config.Overrides `json:"profileOverrides,omitempty"`
	ProxyIcons       map[string]string           `json:"proxyIcons,omitempty"`
	Devices          []config.DeviceAlias        `json:"devices,omitempty"`
	AutoSwitch       *config.AutoSwitchConfig    `json:"autoSwitch,omitempty"`
	Home             *config.HomeGatewayConfig   `json:"home,omitempty"`
	Plugins          *plugins.BackupState        `json:"plugins,omitempty"`
}

// LiteStatus is a zero-diagnostics, zero-full-clone runtime snapshot for hot-path callers
// (Android TUN proxy resolver, Android /info polling, Desktop tray/menu-bar monitor).
type LiteStatus struct {
	AppMode       config.AppMode `json:"appMode"`
	Initialized   bool           `json:"initialized"`
	Running       bool           `json:"running"`
	PID           int            `json:"pid"`
	ActiveProfile string         `json:"activeProfile,omitempty"`
	MixedPort     int            `json:"mixedPort"`
	SocksPort     int            `json:"socksPort"`
	HTTPPort      int            `json:"httpPort"`
	ControlAddr   string         `json:"controlAddr"`
	ControlSecret string         `json:"controlSecret,omitempty"`
	BindAddress   string         `json:"bindAddress,omitempty"`
	HasCore       bool           `json:"hasCore"`
	CoreVersion   string         `json:"coreVersion,omitempty"`
	LastError     string         `json:"lastError,omitempty"`
	HasAuth       bool           `json:"hasAuth,omitempty"`
	AuthUser      string         `json:"-"`
	AuthPass      string         `json:"-"`
}

type cachedRuntimeMeta struct {
	stamp       config.FileStamp
	valid       bool
	hasConfig   bool
	ports       EffectivePorts
	bindAddress string
	summary     compiler.RuntimeSummary
	authUser    string
	authPass    string
	hasAuth     bool
}

type cachedChainStatuses struct {
	stamp   config.FileStamp
	valid   bool
	entries []compiler.ChainCompileStatus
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
	telemetry      *telemetry.Tracker
	notifier       *notify.Dispatcher
	plugins        *plugins.Manager
	relayMgr       *relay.Manager
	audit          *audit.Logger
	internalCtl    string
	internalSecret string
	legacyEnv      config.LegacyEnv
	readOnlySecret string

	// Fine-grained concurrency controls:
	// - applyMu: strictly protects short config-compile/write/reload/process transitions (never held across remote downloads)
	// - modeMu: protects appMode reads/writes
	// - iconMu / deviceMu: protect lightweight metadata writes independently of core apply
	// - inflightMu: singleflight guard for concurrent long network tasks (sub refresh, geodata, core upgrade)
	// - geoDownloadMu: serializes GeoData disk writes and on-demand auto-downloads completely outside applyMu
	// - metaMu: caches parsed runtime YAML summary/ports/auth so /overview polling does zero YAML parsing
	applyMu       sync.Mutex
	modeMu        sync.RWMutex
	iconMu        sync.Mutex
	deviceMu      sync.Mutex
	inflightMu    sync.Mutex
	inflight      map[string]bool
	geoDownloadMu sync.Mutex
	metaMu        sync.RWMutex
	rtMeta        cachedRuntimeMeta
	chainCache    cachedChainStatuses

	diagMu    sync.Mutex
	diagCache diagnostics.Report
	diagAt    time.Time
	diagPID   int

	appMode config.AppMode
	version string

	coreMu           sync.Mutex
	activeBin        string
	coreReleaseCache *mihomo.ReleaseInfo
	coreCheckedAt    time.Time

	appUpdateMu      sync.Mutex
	appReleaseCache  *selfupdate.ReleaseInfo
	appCheckedAt     time.Time
	onRequestRestart func(targetBin string)
	onOpenInstaller  func(filePath string) error

	webdavSyncMu         sync.Mutex
	webdavMu             sync.Mutex
	webdavDebounceTimer  *time.Timer
	webdavDebounceReason string
	webdavClosed         bool

	lifecycleMu sync.Mutex

	androidNet androidNetworkState

	baseCtx       context.Context
	baseCancel    context.CancelFunc
	powerSave     atomic.Bool
	unregPressure func()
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
	stateDir := ""
	if !store.IsReadOnly() {
		logsDir = store.LogsDir()
		stateDir = store.StateDir()
	}
	auditLog := audit.NewLogger(logsDir)

	internalSecret := randomToken(16)
	activeBin, initialCoreVer := resolveInitialMihomoBin(opts.MihomoBin, store)
	initialMode := config.AppModeSetup
	if store.IsReadOnly() {
		initialMode = config.AppModeReadOnly
	} else if store.HasState() || legacyEnv.SubURL != "" || store.HasRuntimeConfig() {
		initialMode = config.AppModeManaged
	}
	baseCtx, baseCancel := context.WithCancel(context.Background())
	svc := &Service{
		opts:           opts,
		store:          store,
		compiler:       compiler.New(),
		scheduler:      scheduler.New(),
		ruleBrowser:    rulesets.NewBrowser(stateDir),
		ruleInspector:  rulesets.NewProviderInspector(opts.ConfigDir, activeBin, filepath.SplitList(legacyEnv.SafePaths)),
		prober:         netprobe.NewProber(),
		audit:          auditLog,
		internalCtl:    opts.InternalCtl,
		internalSecret: internalSecret,
		legacyEnv:      legacyEnv,
		appMode:        initialMode,
		version:        appVersion,
		activeBin:  activeBin,
		inflight:   map[string]bool{},
		androidNet: newAndroidNetworkState(opts.AndroidSystemDNS, opts.AndroidPrivateDNSHost),
		baseCtx:    baseCtx,
		baseCancel: baseCancel,
	}
	if st, err := store.LoadSettings(); err == nil && st.Geodata.GithubMirror != "" {
		svc.ruleBrowser.SetGithubMirror(st.Geodata.GithubMirror)
		svc.ruleInspector.SetGithubMirror(st.Geodata.GithubMirror)
	}
	svc.prober.SetMMDBPaths(
		filepath.Join(opts.ConfigDir, "country.mmdb"),
		filepath.Join(opts.ConfigDir, "Country.mmdb"),
		filepath.Join(opts.GeodataDir, "country.mmdb"),
	)

	svc.supervisor = mihomo.NewSupervisor(mihomo.SupervisorConfig{
		BinaryPath:     activeBin,
		ConfigDir:      opts.ConfigDir,
		ConfigFile:     store.ConfigFile(),
		PIDFile:        opts.PIDFile,
		InternalCtl:    opts.InternalCtl,
		InternalSecret: internalSecret,
		SafePaths:      legacyEnv.SafePaths,
		BaseContext:    baseCtx,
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

	svc.notifier = notify.NewDispatcher(
		func() config.NotifySettings {
			st, err := store.LoadSettings()
			if err != nil {
				return config.DefaultNotifySettings()
			}
			return st.Notify
		},
		func() string {
			if svc.supervisor.IsRunning() {
				return svc.localHTTPProxyURL()
			}
			return ""
		},
		func(msg string) {
			auditLog.Warn("notify", msg)
		},
	)
	svc.notifier.SetBaseContext(baseCtx)

	svc.autoSwitch = autoswitch.NewEngine(store, svc.supervisor, svc.prober, auditLog)
	svc.autoSwitch.SetOnSwitch(func(policyName, group, fromNode, toNode, reason string) {
		svc.notifier.Emit(notify.Event{
			Key:      "autoswitch:" + group,
			Category: "auto_switch",
			Level:    "info",
			Title:    fmt.Sprintf("智能选路已切换：%s", group),
			Message:  fmt.Sprintf("策略「%s」将 %s 从「%s」切换为「%s」。\n原因：%s", policyName, group, fromNode, toNode, reason),
			Cooldown: 2 * time.Minute,
		})
	})

	svc.supervisor.SetHooks(
		func(ctx context.Context, reason string) {
			svc.invalidateDiagnosticsCache()
			svc.prober.InvalidateCache()
			svc.runLifecycleHook("up")
			restoreCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			svc.autoSwitch.RestorePersistedSelections(restoreCtx)
		},
		func(reason string, paused bool, recentStderr []string) {
			svc.invalidateDiagnosticsCache()
			// Tear down transparent proxy & dnsmasq takeover immediately on any unexpected crash
			// instead of leaving LAN DNS/traffic blackholed through the crash-backoff window.
			svc.runLifecycleHook("down")
			title := "Mihomo 内核异常退出"
			if paused {
				title = "Mihomo 内核连续崩溃已触发熔断"
			}
			tail := ""
			if len(recentStderr) > 0 {
				start := len(recentStderr) - 5
				if start < 0 {
					start = 0
				}
				tail = "\n最近日志：\n" + strings.Join(recentStderr[start:], "\n")
			}
			svc.notifier.Emit(notify.Event{
				Key:      fmt.Sprintf("core-crash:%v", paused),
				Category: "core_crash",
				Level:    "error",
				Title:    title,
				Message:  reason + tail,
				Cooldown: 3 * time.Minute,
			})
		},
	)

	svc.telemetry = telemetry.NewTracker(stateDir, svc.supervisor)
	svc.relayMgr = relay.NewManager(func(level, msg string) {
		switch level {
		case "error":
			auditLog.Error("home", msg)
		case "warn":
			auditLog.Warn("home", msg)
		default:
			auditLog.Info("home", msg)
		}
	})
	svc.plugins = plugins.NewManager(stateDir, store.IsReadOnly(), &pluginHostBridge{svc: svc})
	svc.notifier.SetPluginBroadcaster(
		func(ctx context.Context, excludePluginID string, evt notify.Event) {
			svc.plugins.BroadcastNotify(ctx, excludePluginID, plugins.NotifyPayload{
				Category:  evt.Category,
				Level:     evt.Level,
				Title:     evt.Title,
				Message:   evt.Message,
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			})
		},
		svc.plugins.HasEnabledNotifyPlugins,
	)

	// Register memory-pressure relief hook to drop non-critical caches and idle sockets before OOM.
	svc.unregPressure = memguard.RegisterPressureHook(func() {
		svc.store.PurgeMemoryCache()
		svc.ruleInspector.PurgeCache()
		svc.ruleBrowser.PurgeCache()
		svc.prober.PurgeCache()
		svc.plugins.PurgeCache()
		svc.telemetry.PurgeCache()
		netutil.CloseIdleConnections()
	})

	return svc, nil
}

// SetPowerSaveMode pauses or resumes periodic background polling/streaming loops
// (telemetry /traffic + /connections, autoswitch timer) for mobile Doze/screen-off or laptop sleep.
func (s *Service) SetPowerSaveMode(paused bool) {
	s.powerSave.Store(paused)
	if s.telemetry != nil {
		s.telemetry.SetPaused(paused)
	}
	if s.autoSwitch != nil {
		s.autoSwitch.SetPaused(paused)
	}
}

// IsPowerSaveMode reports whether background power-save pause is currently active.
func (s *Service) IsPowerSaveMode() bool {
	return s.powerSave.Load()
}

// GetLiteStatus returns a lightweight runtime status snapshot without diagnostics probing
// or deep-cloning Settings / Profiles slices.
func (s *Service) GetLiteStatus() LiteStatus {
	readOnly := s.store.IsReadOnly()
	initialized := readOnly
	if !readOnly {
		if initFlag, err := s.store.LoadSettingsInitialized(); err == nil {
			initialized = initFlag
		}
	}

	st := s.supervisor.QuickStatus()
	meta := s.getRuntimeMeta()
	ports := meta.ports
	if !meta.hasConfig {
		ports = EffectivePorts{HTTP: 7890, Socks: 7891, Mixed: 7892}
	}

	binPath := s.supervisor.BinaryPath()
	hasCore := false
	if strings.TrimSpace(binPath) != "" {
		if info, err := os.Stat(binPath); err == nil && !info.IsDir() {
			hasCore = true
		}
	}

	return LiteStatus{
		AppMode:       s.AppMode(),
		Initialized:   initialized,
		Running:       st.Running,
		PID:           st.PID,
		ActiveProfile: s.store.LoadActiveProfileName(),
		MixedPort:     ports.Mixed,
		SocksPort:     ports.Socks,
		HTTPPort:      ports.HTTP,
		ControlAddr:   s.internalCtl,
		ControlSecret: s.internalSecret,
		BindAddress:   meta.bindAddress,
		HasCore:       hasCore,
		CoreVersion:   st.Version,
		LastError:     st.LastError,
		HasAuth:       meta.hasAuth,
		AuthUser:      meta.authUser,
		AuthPass:      meta.authPass,
	}
}

func (s *Service) Store() *config.Store           { return s.store }
func (s *Service) Supervisor() *mihomo.Supervisor { return s.supervisor }
func (s *Service) Audit() *audit.Logger           { return s.audit }
func (s *Service) InternalCtl() string            { return s.internalCtl }
func (s *Service) InternalSecret() string         { return s.internalSecret }
func (s *Service) Version() string                { return s.version }

func (s *Service) AppMode() config.AppMode {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	return s.appMode
}

func (s *Service) setAppMode(mode config.AppMode) {
	s.modeMu.Lock()
	s.appMode = mode
	s.modeMu.Unlock()
}

func (s *Service) ActiveSecret() string {
	if s.store.IsReadOnly() {
		if s.legacyEnv.Secret != "" {
			return s.legacyEnv.Secret
		}
		return s.readOnlySecret
	}
	secret, err := s.store.LoadSettingsSecret()
	if err != nil {
		return s.legacyEnv.Secret
	}
	return secret
}

func (s *Service) Bootstrap(ctx context.Context) error {
	if !s.store.IsDirReadOnly() {
		s.installBundledGeodata()
	}

	if s.store.IsReadOnly() {
		s.setAppMode(config.AppModeReadOnly)
		if !s.store.HasRuntimeConfig() {
			return fmt.Errorf("只读模式下未找到配置文件: %s", s.store.ConfigFile())
		}
		if raw, err := s.store.ReadRuntimeConfig(); err == nil {
			s.readOnlySecret = compiler.ExtractSecret(raw)
			s.refreshRuntimeMeta(raw)
		}
		s.audit.Info("bootstrap", "检测到只读挂载，以只读兼容模式启动 Mihomo")
		if err := s.supervisor.Start(ctx); err != nil {
			return err
		}
		s.telemetry.Start()
		return nil
	}

	if s.store.HasState() {
		return s.bootstrapFromState(ctx)
	}

	// First v3 boot in writable dir: check v2 env vars or existing config.yaml.
	if s.legacyEnv.SubURL != "" || s.store.HasRuntimeConfig() {
		return s.bootstrapMigrateV2(ctx)
	}

	// Pure zero-env v3 first boot: start control plane in setup wizard mode!
	s.setAppMode(config.AppModeSetup)
	s.audit.Info("bootstrap", "首次零配置启动，等待在浏览器初始化向导中完成配置")
	s.scheduler.Start()
	s.autoSwitch.Start()
	s.telemetry.Start()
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
		s.setAppMode(config.AppModeSetup)
		s.scheduler.Start()
		s.autoSwitch.Start()
		s.telemetry.Start()
		return nil
	}

	s.setAppMode(config.AppModeManaged)
	if s.hasOpenWrtCompilerOverrides() && profiles.ActiveID != "" {
		s.applyMu.Lock()
		err := s.compileAndApplyActiveLocked(ctx, "启动同步 OpenWrt 网关配置", false)
		s.applyMu.Unlock()
		if err != nil {
			s.audit.Warn("bootstrap", "同步 OpenWrt 网关配置失败，尝试回退现有 config.yaml: "+err.Error())
			if s.store.HasRuntimeConfig() {
				if raw, rErr := s.store.ReadRuntimeConfig(); rErr == nil {
					s.refreshRuntimeMeta(raw)
				}
				if sErr := s.supervisor.Start(ctx); sErr != nil {
					s.audit.Error("bootstrap", "回退现有 config.yaml 启动失败: "+sErr.Error())
				}
			}
		}
	} else if s.store.HasRuntimeConfig() {
		if raw, err := s.store.ReadRuntimeConfig(); err == nil {
			s.refreshRuntimeMeta(raw)
		}
		if err := s.supervisor.Start(ctx); err != nil {
			s.audit.Error("bootstrap", "现有 config.yaml 启动失败: "+err.Error())
		}
	} else if profiles.ActiveID != "" {
		s.applyMu.Lock()
		err := s.compileAndApplyActiveLocked(ctx, "启动恢复编译", false)
		s.applyMu.Unlock()
		if err != nil {
			s.audit.Error("bootstrap", "启动编译激活配置失败: "+err.Error())
		}
	}
	s.syncScheduler()
	s.scheduler.Start()
	s.autoSwitch.Start()
	s.telemetry.Start()
	s.syncRelayManager()
	go s.checkSubscriptionAlerts()
	return nil
}

func (s *Service) bootstrapMigrateV2(ctx context.Context) error {
	s.setAppMode(config.AppModeManaged)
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
		s.refreshRuntimeMeta(raw)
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
			s.applyMu.Lock()
			err := s.compileAndApplyActiveLocked(ctx, "v2 本地配置导入", false)
			s.applyMu.Unlock()
			if err != nil {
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
	s.telemetry.Start()
	return nil
}

func (s *Service) bootstrapLegacySubscription(ctx context.Context, profileID string) error {
	hadExisting := s.store.HasRuntimeConfig()
	var existingBackup []byte
	if hadExisting {
		existingBackup, _ = s.store.ReadRuntimeConfig()
	}

	// 1. Try direct fetch first with a short timeout so blocked networks fail fast and fall back.
	directCtx, directCancel := context.WithTimeout(ctx, 15*time.Second)
	directErr := s.RefreshProfile(directCtx, profileID, config.ProxyStrategyDirect)
	directCancel()
	if directErr == nil {
		s.audit.Info("bootstrap", "已通过直连导入 v2 订阅并启动 Mihomo")
		return nil
	}
	s.audit.Warn("bootstrap", "首次直连拉取订阅失败: "+directErr.Error())

	// 2. If existing config.yaml exists, start it first then try local proxy update.
	if hadExisting && len(existingBackup) > 0 {
		_ = s.store.WriteRuntimeConfig(existingBackup)
		s.refreshRuntimeMeta(existingBackup)
		if err := s.supervisor.Start(ctx); err == nil {
			s.audit.Warn("bootstrap", "直连不可用，已先用现有本地配置启动，后台尝试走本地代理更新订阅")
			go func() {
				timer := time.NewTimer(2 * time.Second)
				defer timer.Stop()
				select {
				case <-s.baseCtx.Done():
					return
				case <-timer.C:
				}
				bgCtx, cancel := context.WithTimeout(s.baseCtx, 2*time.Minute)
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
	if s.baseCancel != nil {
		s.baseCancel()
	}
	if s.unregPressure != nil {
		s.unregPressure()
	}
	s.stopAndroidNetworkWatcher()
	s.stopWebDAVWorker()
	if s.relayMgr != nil {
		s.relayMgr.Stop()
	}
	s.telemetry.Stop()
	s.autoSwitch.Stop()
	s.scheduler.Stop()
	_ = s.supervisor.Stop()
	if s.prober != nil {
		s.prober.PurgeCache()
	}
	s.runLifecycleHook("down")
}

func (s *Service) hasOpenWrtCompilerOverrides() bool {
	return s.opts.AndroidSandbox ||
		strings.TrimSpace(s.opts.OpenWrtProxyMode) != "" ||
		s.opts.RoutingMark > 0 ||
		s.opts.ForceRedirPort > 0 ||
		s.opts.ForceTProxyPort > 0 ||
		strings.TrimSpace(s.opts.ForceTUNDevice) != "" ||
		s.opts.DisableTUNAutoRedirect ||
		len(s.opts.TUNRouteExcludeCIDRs) > 0 ||
		strings.TrimSpace(s.opts.EnsureDNSListen) != ""
}

// runLifecycleHook invokes an optional host-level hook (e.g. OpenWrt fw4/dnsmasq sync)
// whenever Mihomo becomes ready ("up") or stops/shuts down ("down").
func (s *Service) runLifecycleHook(action string) {
	hook := strings.TrimSpace(s.opts.LifecycleHook)
	if hook == "" {
		return
	}
	info, err := os.Stat(hook)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return
	}

	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()

	if action == "up" && s.supervisor != nil && !s.supervisor.Status().Running {
		return
	}
	if action == "down" && s.supervisor != nil && s.supervisor.Status().Running {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, hook, action).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			s.audit.Warn("lifecycle", fmt.Sprintf("生命周期钩子 %s %s 失败: %v (%s)", hook, action, err, msg))
		} else {
			s.audit.Warn("lifecycle", fmt.Sprintf("生命周期钩子 %s %s 失败: %v", hook, action, err))
		}
	}
}

// HealthCheck reports real runtime health for Docker HEALTHCHECK and external probes.
func (s *Service) HealthCheck() HealthReport {
	mode := s.AppMode()
	st := s.supervisor.Status()

	if mode == config.AppModeSetup {
		return HealthReport{
			Healthy:       true,
			Mode:          mode,
			MihomoRunning: st.Running,
			ManualStopped: st.ManualStopped,
			Reason:        "setup standby",
		}
	}
	if st.Running {
		return HealthReport{
			Healthy:       true,
			Mode:          mode,
			MihomoRunning: true,
		}
	}
	if st.ManualStopped {
		return HealthReport{
			Healthy:       true,
			Mode:          mode,
			MihomoRunning: false,
			ManualStopped: true,
			Reason:        "manually stopped",
		}
	}
	// If no runtime config has ever been generated (e.g., initial subscription fetch failed in managed mode),
	// keep control plane reachable instead of crash-looping the container.
	if !s.store.HasRuntimeConfig() {
		return HealthReport{
			Healthy:       true,
			Mode:          mode,
			MihomoRunning: false,
			Reason:        "awaiting valid runtime config",
		}
	}
	return HealthReport{
		Healthy:       false,
		Mode:          mode,
		MihomoRunning: false,
		Reason:        "mihomo core is not running unexpectedly",
	}
}

// AuthStatusReport is a lightweight auth/bootstrap check that avoids heavy diagnostics probing.
type AuthStatusReport struct {
	AuthEnabled bool           `json:"authEnabled"`
	Initialized bool           `json:"initialized"`
	Mode        config.AppMode `json:"mode"`
	ReadOnly    bool           `json:"readOnly"`
	Version     string         `json:"version"`
}

func (s *Service) GetAuthStatus() AuthStatusReport {
	readOnly := s.store.IsReadOnly()
	initialized := readOnly
	if !readOnly {
		if initFlag, err := s.store.LoadSettingsInitialized(); err == nil {
			initialized = initFlag
		}
	}
	return AuthStatusReport{
		AuthEnabled: s.ActiveSecret() != "",
		Initialized: initialized,
		Mode:        s.AppMode(),
		ReadOnly:    readOnly,
		Version:     s.version,
	}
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

	meta := s.getRuntimeMeta()
	overviewPorts := meta.ports
	if !meta.hasConfig {
		// Provide default suggested ports for UI display only before any config.yaml exists.
		overviewPorts = EffectivePorts{HTTP: 7890, Socks: 7891, Mixed: 7892}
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

	authEnabled := settings.Secret != ""
	if s.store.IsReadOnly() {
		authEnabled = s.ActiveSecret() != ""
	}
	return Overview{
		Version:        s.version,
		Mode:           s.AppMode(),
		ReadOnly:       s.store.IsReadOnly(),
		Initialized:    s.store.IsReadOnly() || settings.Initialized,
		AuthEnabled:    authEnabled,
		ActiveProfile:  active,
		Mihomo:         mihomoStatus,
		Ports:          overviewPorts,
		Runtime:        meta.summary,
		Diagnostics:    s.getDiagnostics(mihomoStatus.PID),
		RemoteBackends: backends,
	}
}

func (s *Service) invalidateDiagnosticsCache() {
	s.diagMu.Lock()
	s.diagAt = time.Time{}
	s.diagMu.Unlock()
}

func (s *Service) getDiagnostics(mihomoPID int) diagnostics.Report {
	s.diagMu.Lock()
	if !s.diagAt.IsZero() && s.diagPID == mihomoPID && time.Since(s.diagAt) < diagCacheTTL {
		rep := s.diagCache
		s.diagMu.Unlock()
		return rep
	}
	s.diagMu.Unlock()

	rep := diagnostics.ProbeWithMihomoPID(s.opts.ConfigDir, s.opts.HooksDir, s.store.IsReadOnly(), mihomoPID)
	s.diagMu.Lock()
	s.diagCache = rep
	s.diagAt = time.Now()
	s.diagPID = mihomoPID
	s.diagMu.Unlock()
	return rep
}

func (s *Service) GetProxyIcons() (map[string]string, error) {
	return s.store.LoadProxyIcons()
}

func (s *Service) SetProxyIcon(name, icon string) (map[string]string, error) {
	s.iconMu.Lock()
	defer s.iconMu.Unlock()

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
	s.notifyWebDAVConfigChanged("proxy-icon")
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

func (s *Service) acquireTask(key string) bool {
	s.inflightMu.Lock()
	defer s.inflightMu.Unlock()
	if s.inflight[key] {
		return false
	}
	s.inflight[key] = true
	return true
}

func (s *Service) releaseTask(key string) {
	s.inflightMu.Lock()
	delete(s.inflight, key)
	s.inflightMu.Unlock()
}

func (s *Service) getRuntimeMeta() cachedRuntimeMeta {
	// Validate via lightweight os.Stat (zero file reads, zero byte copies, zero SHA256 on hot polls).
	stamp := s.store.RuntimeConfigStamp()
	if !stamp.Exists || stamp.Size == 0 {
		return cachedRuntimeMeta{hasConfig: false}
	}

	s.metaMu.RLock()
	if s.rtMeta.valid && s.rtMeta.stamp == stamp {
		cp := s.rtMeta
		s.metaMu.RUnlock()
		return cp
	}
	s.metaMu.RUnlock()

	raw, err := s.store.ReadRuntimeConfig()
	if err != nil || len(raw) == 0 {
		return cachedRuntimeMeta{hasConfig: false}
	}
	return s.refreshRuntimeMeta(raw)
}

func (s *Service) refreshRuntimeMeta(raw []byte) cachedRuntimeMeta {
	// Parse runtime YAML ONCE (using top-level YAML slicing) instead of three separate YAML unmarshals.
	return s.refreshRuntimeMetaFromParsed(compiler.ExtractRuntimeMeta(raw))
}

func (s *Service) refreshRuntimeMetaFromParsed(parsed compiler.RuntimeMeta) cachedRuntimeMeta {
	ports := EffectivePorts{
		HTTP:   parsed.HTTPPort,
		Socks:  parsed.SocksPort,
		Mixed:  parsed.MixedPort,
		Redir:  parsed.Summary.RedirPort,
		TProxy: parsed.Summary.TProxyPort,
	}

	meta := cachedRuntimeMeta{
		stamp:       s.store.RuntimeConfigStamp(),
		valid:       true,
		hasConfig:   true,
		ports:       ports,
		bindAddress: parsed.BindAddress,
		summary:     parsed.Summary,
		authUser:    parsed.AuthUser,
		authPass:    parsed.AuthPass,
		hasAuth:     parsed.HasAuth,
	}
	s.metaMu.Lock()
	s.rtMeta = meta
	s.chainCache.valid = false
	s.metaMu.Unlock()
	return meta
}

func (s *Service) invalidateRuntimeMeta() {
	s.metaMu.Lock()
	s.rtMeta.valid = false
	s.chainCache.valid = false
	s.metaMu.Unlock()
}

func (s *Service) localHTTPProxyURL() string {
	meta := s.getRuntimeMeta()
	if !meta.hasConfig {
		return ""
	}
	scheme := "http"
	port := meta.ports.HTTP
	if port <= 0 {
		port = meta.ports.Mixed
	}
	if port <= 0 && meta.ports.Socks > 0 {
		scheme = "socks5"
		port = meta.ports.Socks
	}
	if port <= 0 {
		return ""
	}
	u := &url.URL{
		Scheme: scheme,
		Host:   fmt.Sprintf("127.0.0.1:%d", port),
	}
	if meta.hasAuth {
		u.User = url.UserPassword(meta.authUser, meta.authPass)
	}
	return u.String()
}

func (s *Service) syncScheduler() {
	if s.store.IsReadOnly() {
		return
	}
	profiles, _ := s.store.LoadProfiles()
	settings, _ := s.store.LoadSettings()
	var extraJobs []scheduler.CronJob
	if settings.AutoUpdate.AutoUpdateApp || settings.AutoUpdate.AutoUpdateCore {
		auCron := strings.TrimSpace(settings.AutoUpdate.Cron)
		if auCron == "" {
			auCron = "0 4 * * *"
		}
		extraJobs = append(extraJobs, scheduler.CronJob{
			Cron: auCron,
			Fn:   s.runScheduledAutoUpdate,
		})
	}
	if s.plugins != nil {
		extraJobs = append(extraJobs, s.plugins.ExportCronJobs()...)
	}
	if wdCfg, err := s.store.LoadWebDAV(); err == nil && wdCfg.Enabled && strings.TrimSpace(wdCfg.URL) != "" {
		if syncCron := strings.TrimSpace(wdCfg.AutoSyncCron); syncCron != "" {
			extraJobs = append(extraJobs, scheduler.CronJob{
				Cron: syncCron,
				Fn:   s.runScheduledWebDAVSync,
			})
		}
		if bakCron := strings.TrimSpace(wdCfg.AutoBackupCron); bakCron != "" {
			extraJobs = append(extraJobs, scheduler.CronJob{
				Cron: bakCron,
				Fn:   s.runScheduledWebDAVBackup,
			})
		}
	}
	s.scheduler.Sync(
		profiles.Items,
		settings.Geodata.AutoUpdateCron,
		func(profileID string) {
			ctx, cancel := context.WithTimeout(s.baseCtx, 3*time.Minute)
			defer cancel()
			_ = s.RefreshProfile(ctx, profileID, "")
		},
		func() {
			ctx, cancel := context.WithTimeout(s.baseCtx, 5*time.Minute)
			defer cancel()
			_ = s.UpdateGeodata(ctx)
		},
		extraJobs...,
	)
}

func (s *Service) geodataWriteDir() string {
	if s.opts.SymlinkGeodata && strings.TrimSpace(s.opts.GeodataDir) != "" {
		return s.opts.GeodataDir
	}
	return s.opts.ConfigDir
}

func (s *Service) ensureGeodataSymlink(name string) {
	if strings.TrimSpace(s.opts.GeodataDir) == "" || strings.TrimSpace(name) == "" {
		return
	}
	src := filepath.Join(s.opts.GeodataDir, name)
	target := filepath.Join(s.opts.ConfigDir, name)
	if filepath.Clean(src) == filepath.Clean(target) {
		return
	}
	if cur, err := os.Readlink(target); err == nil && filepath.Clean(cur) == filepath.Clean(src) {
		return
	}
	_ = os.Remove(target)
	_ = os.Symlink(src, target)
}

func (s *Service) installBundledGeodata() {
	if s.opts.GeodataDir == "" || s.store.IsDirReadOnly() {
		return
	}
	entries, err := os.ReadDir(s.opts.GeodataDir)
	if err != nil {
		return
	}
	useSymlink := s.opts.SymlinkGeodata || s.store.IsConfigReadOnly()
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		src := filepath.Join(s.opts.GeodataDir, entry.Name())
		target := filepath.Join(s.opts.ConfigDir, entry.Name())
		if useSymlink {
			// Replace broken symlinks or missing files with zero-copy symlinks (saves router JFFS flash).
			if info, statErr := os.Lstat(target); statErr == nil {
				if info.Mode()&os.ModeSymlink != 0 {
					if cur, rErr := os.Readlink(target); rErr == nil && filepath.Clean(cur) == filepath.Clean(src) {
						continue
					}
					_ = os.Remove(target)
				} else {
					// Preserve explicit regular file unless SymlinkGeodata forces RAM-backed links.
					if !s.opts.SymlinkGeodata {
						continue
					}
					_ = os.Remove(target)
				}
			}
			if err := os.Symlink(src, target); err == nil {
				continue
			}
		}
		if _, err := os.Stat(target); err == nil {
			continue
		}
		f, openErr := os.Open(src)
		if openErr != nil {
			continue
		}
		_, _ = config.WriteReaderAtomic(target, f, 0o644)
		_ = f.Close()
	}
}

func randomToken(nBytes int) string {
	buf := make([]byte, nBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
