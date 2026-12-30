package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/gangz1o/clash4docker/internal/api"
	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/memguard"
)

var desktopVersion = "3.9.0-desktop"

func main() {
	showVersion := flag.Bool("version", false, "print glash-desktop version and exit")
	listenFlag := flag.String("listen", envOrDefault("GLASH_DESKTOP_LISTEN", "127.0.0.1:19095"), "local HTTP listen address for embedded Glash control plane")
	configDirFlag := flag.String("config-dir", strings.TrimSpace(os.Getenv("CONFIG_DIR")), "override Glash config directory")
	mihomoBinFlag := flag.String("mihomo-bin", strings.TrimSpace(os.Getenv("MIHOMO_BIN")), "override mihomo core binary path")
	webDistFlag := flag.String("web-dist", strings.TrimSpace(os.Getenv("GLASH_WEB_DIST")), "override web dist directory")
	downloadCoreFlag := flag.Bool("download-core", false, "automatically download official Mihomo core if missing")
	startHiddenFlag := flag.Bool("hidden", false, "start minimized to menu bar / system tray")
	devtoolsFlag := flag.Bool("devtools", false, "enable web inspector DevTools")
	flag.Parse()

	if *showVersion {
		fmt.Printf("glash-desktop %s (%s/%s, mygo %s)\n", desktopVersion, runtime.GOOS, runtime.GOARCH, mygo.Version)
		os.Exit(0)
	}

	log.SetFlags(log.LstdFlags)
	mygo.App.SetName("Glash")
	mygo.App.SetVersion(desktopVersion)
	if !mygo.App.RequestSingleInstanceLock() {
		log.Println("[glash-desktop] 已有 Glash Desktop 实例在运行，正在唤醒现有窗口...")
		os.Exit(0)
	}

	userDataDir := resolveUserDataDir()
	resourcesDir, _ := mygo.App.Path(mygo.PathResources)
	configDir := strings.TrimSpace(*configDirFlag)
	if configDir == "" {
		configDir = filepath.Join(userDataDir, "config")
	}
	geodataDir := resolveGeodataDir(resourcesDir, userDataDir)
	hooksDir := filepath.Join(userDataDir, "hooks.d")
	pidFile := filepath.Join(userDataDir, "mihomo.pid")
	for _, dir := range []string{userDataDir, configDir, geodataDir, hooksDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Fatalf("[glash-desktop] 创建数据目录 %s 失败: %v", dir, err)
		}
	}

	if strings.TrimSpace(os.Getenv("GLASH_MANAGED_BY")) == "" {
		_ = os.Setenv("GLASH_MANAGED_BY", "desktop-app")
	}

	budget := memguard.InitDesktop()
	mihomoBin, mihomoExists, mihomoSource := prepareMihomoBinary(*mihomoBinFlag, resourcesDir, userDataDir)
	internalCtl := pickFreeLoopbackAddr("127.0.0.1:19096")
	log.Printf("[glash-desktop] v%s (%s/%s) | %s", desktopVersion, runtime.GOOS, runtime.GOARCH, budget.Summary())
	log.Printf("[glash-desktop] configDir=%s | mihomoBin=%s (exists=%v, source=%s) | internalCtl=%s", configDir, mihomoBin, mihomoExists, mihomoSource, internalCtl)

	svc, err := app.NewService(app.Options{
		ConfigDir:         configDir,
		GeodataDir:        geodataDir,
		HooksDir:          hooksDir,
		MihomoBin:         mihomoBin,
		PIDFile:           pidFile,
		InternalCtl:       internalCtl,
		UpdateDownloadDir: filepath.Join(userDataDir, "updates"),
	}, desktopVersion)
	if err != nil {
		log.Fatalf("[glash-desktop] 初始化 Glash 服务失败: %v", err)
	}
	svc.SetInstallerOpenHandler(openDesktopInstaller)

	settingsStore := newDesktopSettingsStore(userDataDir)
	sysProxy := newSystemProxyManager()
	apiServer := api.NewServer(svc)
	appCtx, appCancel := context.WithCancel(context.Background())
	bootCtx, cancelBoot := context.WithTimeout(appCtx, 3*time.Minute)
	d := &desktopApp{
		svc:        svc,
		monitor:    newRuntimeMonitor(svc, mihomoBin, sysProxy.Enabled),
		configDir:  configDir,
		mihomoBin:  mihomoBin,
		settings:   settingsStore,
		sysProxy:   sysProxy,
		devtools:   *devtoolsFlag,
		appCtx:     appCtx,
		appCancel:  appCancel,
		bootCancel: cancelBoot,
	}
	d.prefsWin = newDesktopSettingsWindow(d)

	desktopMux := newDesktopHTTPServer(svc, apiServer.Handler(), *webDistFlag, sysProxy, settingsStore, d.applyDesktopSettings, mihomoBin, configDir)
	ln, actualAddr, err := listenPreferredLoopback(*listenFlag)
	if err != nil {
		log.Fatalf("[glash-desktop] 监听本地控制面失败: %v", err)
	}
	d.httpMux = desktopMux
	d.listenAddr = actualAddr
	d.httpServer = &http.Server{
		Addr:              actualAddr,
		Handler:           desktopMux,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Apply saved appearance & Dock visibility before App.Run starts the event loop.
	initialCfg := settingsStore.Get()
	mygo.Theme.SetSource(themeSourceFor(initialCfg.Theme))
	if runtime.GOOS == "darwin" && initialCfg.HideDockIcon {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	}

	go func() {
		log.Printf("[glash-desktop] 本地控制面已监听 http://%s (uiSource=%s)", actualAddr, desktopMux.uiSource)
		if err := d.httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[glash-desktop] HTTP 服务异常退出: %v", err)
		}
	}()
	go d.runBootstrap(bootCtx, mihomoExists, *downloadCoreFlag)

	mygo.App.SetMenu(d.buildAppMenu())
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func(_ []string, _ string) { d.showMainWindow() })
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		mygo.ClearNotifications()
		if !hasVisibleWindows {
			d.showMainWindow()
		}
	})
	// Fast UI-only teardown on quit so macOS never beachballs waiting for backend shutdown.
	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) { d.closeUI() })

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		if sig, ok := <-sigCh; ok {
			log.Printf("[glash-desktop] 收到系统信号 %s，正在优雅退出...", sig)
			mygo.App.Quit()
		}
	}()

	mygo.App.WhenReady(func() { d.onReady(*startHiddenFlag) })

	runErr := mygo.App.Run()
	d.closeUI()
	d.shutdownBackend()
	if runErr != nil {
		log.Fatalf("[glash-desktop] 桌面运行异常: %v", runErr)
	}
	log.Println("[glash-desktop] 已安全退出")
}

func resolveUserDataDir() string {
	if p, err := mygo.App.Path(mygo.PathUserData); err == nil && strings.TrimSpace(p) != "" {
		return p
	}
	if cfg, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfg) != "" {
		return filepath.Join(cfg, "Glash")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".glash-desktop")
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
