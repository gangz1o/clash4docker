package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gangz1o/clash4docker/internal/api"
	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/relay"
	"github.com/gangz1o/clash4docker/internal/selfupdate"
)

var version = "3.9.1"

func main() {
	// Fast-path relay-server subcommand for VPS deployments using the same binary/image.
	if len(os.Args) > 1 && os.Args[1] == "relay-server" {
		os.Exit(relay.RunServerCLI(os.Args[2:]))
	}

	// Fast-path healthcheck / version before initializing HTTP stack or extra runtime threads
	// so every 30s Docker HEALTHCHECK or self-update probe uses minimal RSS on tight cgroup containers.
	if isVersionInvocation(os.Args[1:]) {
		runtime.GOMAXPROCS(1)
		fmt.Printf("glashd %s (%s/%s)\n", selfupdate.NormalizeVersion(version), runtime.GOOS, runtime.GOARCH)
		os.Exit(0)
	}
	if isHealthcheckInvocation(os.Args[1:]) {
		runtime.GOMAXPROCS(1)
		debug.SetGCPercent(20)
		debug.SetMemoryLimit(16 * memguard.MiB)
		os.Exit(runHealthcheck())
	}

	healthcheck := flag.Bool("healthcheck", false, "probe local glashd /healthz endpoint and exit")
	showVersion := flag.Bool("version", false, "print glashd version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("glashd %s (%s/%s)\n", selfupdate.NormalizeVersion(version), runtime.GOOS, runtime.GOARCH)
		os.Exit(0)
	}
	if *healthcheck {
		runtime.GOMAXPROCS(1)
		debug.SetGCPercent(20)
		debug.SetMemoryLimit(16 * memguard.MiB)
		os.Exit(runHealthcheck())
	}

	log.SetFlags(log.LstdFlags)
	configDir := envOrDefault("CONFIG_DIR", envOrDefault("MIHOMO_CONFIG_DIR", "/root/.config/mihomo"))

	// If a newer in-panel self-updated binary exists in the persistent config volume,
	// hand off immediately via syscall.Exec (preserving PID under tini/systemd) with crash-guard rollback.
	// Skip when managed by an OS/router package manager (e.g. OpenWrt opkg/apk or Merlin Koolcenter)
	// so package upgrades take effect cleanly without keeping duplicate binaries on flash.
	if !isExternallyManagedPkg(os.Getenv("GLASH_MANAGED_BY")) {
		if decision := selfupdate.PrepareManagedExec(context.Background(), configDir, version); decision.ShouldExec {
			curExe, _ := os.Executable()
			argv := append([]string{decision.BinaryPath}, os.Args[1:]...)
			nextEnv := selfupdate.WithSelfExecEnv(os.Environ(), decision.BundledVersion, curExe)
			log.Printf("[glashd] 切换到在线更新版本 %s (镜像内置 %s): %s", decision.TargetVersion, decision.BundledVersion, decision.BinaryPath)
			if err := selfupdate.ExecReplace(decision.BinaryPath, argv, nextEnv); err != nil {
				log.Printf("[glashd] 切换在线更新版本失败，继续使用当前版本 %s: %v", version, err)
			}
		}
	}

	budget := memguard.Init()
	log.Printf("[glashd] %s", budget.Summary())
	watchdogCtx, cancelWatchdog := context.WithCancel(context.Background())
	defer cancelWatchdog()
	memguard.StartWatchdog(watchdogCtx)
	defer memguard.StopWatchdog()

	listenAddr := envOrDefault("GLASH_LISTEN", ":9090")
	geodataDir := envOrDefault("GEODATA_DIR", "/app/geodata")
	hooksDir := envOrDefault("HOOK_DIR", "/app/hooks.d")
	mihomoBin := envOrDefault("MIHOMO_BIN", "/app/mihomo")
	pidFile := envOrDefault("PID_FILE", "/var/run/mihomo.pid")
	internalCtl := envOrDefault("GLASH_INTERNAL_CTL", app.DefaultInternalCtl)

	proxyMode := strings.TrimSpace(envOrDefault("GLASH_PROXY_MODE", os.Getenv("GLASH_OPENWRT_PROXY_MODE")))

	svc, err := app.NewService(app.Options{
		ConfigDir:              configDir,
		GeodataDir:             geodataDir,
		HooksDir:               hooksDir,
		MihomoBin:              mihomoBin,
		PIDFile:                pidFile,
		InternalCtl:            internalCtl,
		OpenWrtProxyMode:       proxyMode,
		RoutingMark:            envIntOrZero("GLASH_ROUTING_MARK"),
		ForceRedirPort:         envIntOrZero("GLASH_REDIR_PORT"),
		ForceTProxyPort:        envIntOrZero("GLASH_TPROXY_PORT"),
		ForceTUNDevice:         strings.TrimSpace(os.Getenv("GLASH_TUN_DEVICE")),
		DisableTUNAutoRedirect: envBool("GLASH_TUN_NO_AUTO_REDIRECT"),
		TUNRouteExcludeCIDRs:   parseCSVList(os.Getenv("GLASH_TUN_EXCLUDE_CIDRS")),
		SymlinkGeodata:         envBool("GLASH_SYMLINK_GEODATA"),
		EnsureDNSListen:        strings.TrimSpace(os.Getenv("GLASH_ENSURE_DNS_LISTEN")),
		LifecycleHook:          strings.TrimSpace(os.Getenv("GLASH_LIFECYCLE_HOOK")),
	}, version)
	if err != nil {
		log.Fatalf("[glashd] 初始化失败: %v", err)
	}

	restartCh := make(chan string, 1)
	svc.SetRestartHandler(func(targetBin string) {
		select {
		case restartCh <- targetBin:
		default:
		}
	})

	httpServer := &http.Server{
		Addr:              listenAddr,
		Handler:           api.NewServer(svc).Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Start listening as early as possible so Web UI and /healthz stay reachable even during slow bootstrap
	// or if Mihomo fails to start (avoiding fatal crash-loops).
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("[glashd] 监听 %s 失败: %v", listenAddr, err)
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("[glashd] v%s 已监听 %s", version, listenAddr)
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	bootCtx, cancelBoot := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancelBoot()
	go func() {
		if err := svc.Bootstrap(bootCtx); err != nil {
			log.Printf("[glashd] 启动引导出现错误（控制面保持在线以便排错）: %v", err)
			svc.Audit().Error("bootstrap", "启动引导失败（控制面保持在线）: "+err.Error())
		} else {
			log.Printf("[glashd] 启动引导完成 (mode=%s)", svc.AppMode())
		}
		// Listener is bound and control plane bootstrap completed without crash: confirm self-update healthy.
		svc.ConfirmSelfUpdateHealthy()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	var restartTarget string
	select {
	case sig := <-sigCh:
		log.Printf("[glashd] 收到信号 %s，正在优雅关闭...", sig)
	case err := <-errCh:
		log.Printf("[glashd] HTTP 服务异常退出: %v", err)
	case target := <-restartCh:
		restartTarget = target
		log.Printf("[glashd] 收到自更新平滑重启请求，准备切换至 %s...", target)
	}

	// Cancel in-flight bootstrap and run HTTP shutdown (3s) + Mihomo teardown in parallel
	// so Mihomo receives the full grace window to clean up TUN / nftables routes.
	cancelBoot()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		shutCtx, cancelShut := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelShut()
		if err := httpServer.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[glashd] HTTP 服务优雅关闭超时: %v", err)
			_ = httpServer.Close()
		}
	}()
	go func() {
		defer wg.Done()
		svc.Shutdown()
	}()
	wg.Wait()

	if restartTarget != "" {
		bundledVer := selfupdate.BundledVersionFromEnv(version)
		bundledBin := os.Getenv(selfupdate.EnvBundledBin)
		if bundledBin == "" {
			bundledBin, _ = os.Executable()
		}
		argv := append([]string{restartTarget}, os.Args[1:]...)
		nextEnv := selfupdate.WithSelfExecEnv(os.Environ(), bundledVer, bundledBin)
		log.Printf("[glashd] 正在原地切换至新版本二进制: %s", restartTarget)
		if err := selfupdate.ExecReplace(restartTarget, argv, nextEnv); err != nil {
			log.Fatalf("[glashd] 原地切换新版本失败: %v", err)
		}
	}
	log.Println("[glashd] 已退出")
}

func isVersionInvocation(args []string) bool {
	for _, a := range args {
		if a == "--version" || a == "-version" || a == "-v" {
			return true
		}
	}
	return false
}

func isHealthcheckInvocation(args []string) bool {
	for _, a := range args {
		if a == "--healthcheck" || a == "-healthcheck" {
			return true
		}
	}
	return false
}

// runHealthcheck probes /healthz via a raw TCP socket with zero net/http.Transport
// or TLS stack allocations to minimize short-lived RSS spikes inside tight containers.
func runHealthcheck() int {
	listenAddr := envOrDefault("GLASH_LISTEN", ":9090")
	targets := healthcheckTargets(listenAddr)

	var lastErr error
	var buf [512]byte
	for _, target := range targets {
		conn, err := net.DialTimeout("tcp", target, 3*time.Second)
		if err != nil {
			lastErr = err
			continue
		}
		_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
		req := "GET /healthz HTTP/1.0\r\nHost: " + target + "\r\nConnection: close\r\n\r\n"
		if _, err := conn.Write([]byte(req)); err != nil {
			_ = conn.Close()
			lastErr = err
			continue
		}
		n, readErr := conn.Read(buf[:])
		_ = conn.Close()
		if n == 0 && readErr != nil {
			lastErr = readErr
			continue
		}
		statusLine := string(buf[:n])
		if nl := strings.IndexByte(statusLine, '\n'); nl >= 0 {
			statusLine = strings.TrimSpace(statusLine[:nl])
		}
		if strings.HasPrefix(statusLine, "HTTP/1.") && strings.Contains(statusLine, " 200") {
			return 0
		}
		lastErr = fmt.Errorf("http://%s/healthz -> %s", target, strings.TrimSpace(statusLine))
	}
	if lastErr != nil {
		fmt.Fprintf(os.Stderr, "[glashd --healthcheck] unhealthy: %v\n", lastErr)
	}
	return 1
}

func healthcheckTargets(listenAddr string) []string {
	host, port, err := net.SplitHostPort(strings.TrimSpace(listenAddr))
	if err != nil || port == "" {
		return []string{"127.0.0.1:9090", "[::1]:9090"}
	}
	switch host {
	case "", "0.0.0.0", "*", "::":
		return []string{
			net.JoinHostPort("127.0.0.1", port),
			net.JoinHostPort("::1", port),
		}
	default:
		return []string{net.JoinHostPort(host, port)}
	}
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOrZero(key string) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func parseCSVList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

func isExternallyManagedPkg(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "openwrt-pkg", "merlin-pkg":
		return true
	default:
		return false
	}
}
