package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gangz1o/clash4docker/internal/api"
	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/memguard"
)

var androidVersion = "3.9.3-android"

const proxyEndpointCacheTTL = 2 * time.Second

func main() {
	showVersion := flag.Bool("version", false, "print glash-android daemon version and exit")
	listenFlag := flag.String("listen", envOrDefault("GLASH_LISTEN", "127.0.0.1:19095"), "local HTTP listen address")
	internalCtlFlag := flag.String("internal-ctl", envOrDefault("GLASH_INTERNAL_CTL", "127.0.0.1:19096"), "Mihomo internal controller address")
	dnsListenFlag := flag.String("dns-listen", envOrDefault("GLASH_DNS_LISTEN", "127.0.0.1:1053"), "Mihomo local DNS listen address")
	configDirFlag := flag.String("config-dir", envOrDefault("CONFIG_DIR", "./config"), "Glash config directory")
	geodataDirFlag := flag.String("geodata-dir", envOrDefault("GEODATA_DIR", "./geodata"), "Glash geodata directory")
	hooksDirFlag := flag.String("hooks-dir", envOrDefault("HOOK_DIR", "./hooks.d"), "Glash hooks directory")
	mihomoBinFlag := flag.String("mihomo-bin", envOrDefault("MIHOMO_BIN", ""), "Mihomo core executable path (nativeLibraryDir/libmihomo.so)")
	pidFileFlag := flag.String("pid-file", envOrDefault("PID_FILE", ""), "Mihomo PID file path")
	tunSockFlag := flag.String("tun-sock", envOrDefault("GLASH_TUN_SOCK", ""), "Unix domain socket path for Android VpnService TUN FD IPC")
	webDistFlag := flag.String("web-dist", envOrDefault("GLASH_WEB_DIST", ""), "optional external web dist directory")
	flag.Parse()

	if *showVersion {
		fmt.Printf("glash-android %s (%s/%s)\n", androidVersion, runtime.GOOS, runtime.GOARCH)
		os.Exit(0)
	}

	log.SetFlags(log.LstdFlags)
	managedByAPK := strings.TrimSpace(os.Getenv("GLASH_MANAGED_BY")) == "android-apk"
	// Prevent in-app self-update from attempting syscall.Exec out of writable app_data_file (blocked on Android 10+ W^X).
	if os.Getenv("GLASH_MANAGED_BY") == "" {
		_ = os.Setenv("GLASH_MANAGED_BY", "android-apk")
	}

	configDir := strings.TrimSpace(*configDirFlag)
	geodataDir := strings.TrimSpace(*geodataDirFlag)
	hooksDir := strings.TrimSpace(*hooksDirFlag)
	pidFile := strings.TrimSpace(*pidFileFlag)
	if pidFile == "" {
		pidFile = filepath.Join(filepath.Dir(configDir), "mihomo.pid")
	}
	glashdPidFile := filepath.Join(filepath.Dir(pidFile), "glashd.pid")

	for _, dir := range []string{configDir, geodataDir, hooksDir, filepath.Dir(pidFile)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Fatalf("[glash-android] 创建目录 %s 失败: %v", dir, err)
		}
	}

	// Bind the requested local HTTP port strictly BEFORE unlinking/creating glash-tun.sock so
	// a second overlapping instance fails fast instead of silently grabbing :0 or clobbering IPC.
	ln, actualAddr, err := listenLoopbackStrict(*listenFlag)
	if err != nil {
		log.Fatalf("[glash-android] 监听本地控制面失败: %v", err)
	}
	writeSelfPIDFile(glashdPidFile)
	defer removeSelfPIDFile(glashdPidFile)

	internalCtl := pickFreeLoopbackAddr(*internalCtlFlag)
	dnsListen := strings.TrimSpace(*dnsListenFlag)
	if dnsListen == "" {
		dnsListen = "127.0.0.1:1053"
	}

	budget := memguard.Init()
	initSystemDNS := parseCSVList(os.Getenv("GLASH_ANDROID_SYSTEM_DNS"))
	initPrivateDNS := strings.TrimSpace(os.Getenv("GLASH_ANDROID_PRIVATE_DNS"))
	log.Printf("[glash-android] v%s (%s/%s) | %s", androidVersion, runtime.GOOS, runtime.GOARCH, budget.Summary())
	log.Printf("[glash-android] configDir=%s | mihomoBin=%s (exec=%v) | internalCtl=%s | dns=%s | sysDNS=%v | privDNS=%q | certDir=%q | certFile=%q",
		configDir, *mihomoBinFlag, isExecutableFile(*mihomoBinFlag), internalCtl, dnsListen,
		initSystemDNS, initPrivateDNS, os.Getenv("SSL_CERT_DIR"), os.Getenv("SSL_CERT_FILE"))

	// OpenWrtProxyMode="tproxy" + EnsureDNSListen + AndroidSandbox keeps Mihomo's built-in TUN
	// disabled (preventing root /dev/net/tun failures on non-root Android), guarantees
	// dns.enable=true & dns.listen=127.0.0.1:1053 with Fake-IP preserved, rewrites broken
	// `system`/`dhcp://` DNS upstreams to real Android physical DNS + safe IP fallbacks,
	// and strips non-root-hostile `routing-mark` / `interface-name` fields.
	svc, err := app.NewService(app.Options{
		ConfigDir:             configDir,
		GeodataDir:            geodataDir,
		HooksDir:              hooksDir,
		MihomoBin:             strings.TrimSpace(*mihomoBinFlag),
		PIDFile:               pidFile,
		InternalCtl:           internalCtl,
		OpenWrtProxyMode:      "tproxy",
		EnsureDNSListen:       dnsListen,
		AndroidSandbox:        true,
		AndroidSystemDNS:      initSystemDNS,
		AndroidPrivateDNSHost: initPrivateDNS,
	}, androidVersion)
	if err != nil {
		_ = ln.Close()
		log.Fatalf("[glash-android] 初始化 Glash 服务失败: %v", err)
	}

	epCache := newProxyEndpointCache(svc, proxyEndpointCacheTTL)
	tun := newTunEngine(epCache.Get, dnsListen)
	tun.SetFallbackDNS(initSystemDNS)

	shutdownReasonCh := make(chan string, 1)
	requestShutdown := func(reason string) {
		select {
		case shutdownReasonCh <- reason:
		default:
		}
	}

	tunIPC, err := startTunIPCServer(*tunSockFlag, tun, tunIPCHooks{
		OnTrim: func() {
			evicted := tun.TrimIdleUDP(10 * time.Second)
			memguard.TriggerPressureRelief(true)
			log.Printf("[glash-android] 收到 TRIM 内存压力指令 (evictedIdleUdp=%d)", evicted)
		},
		OnScreenState: func(interactive bool) {
			svc.SetPowerSaveMode(!interactive)
		},
		OnSystemDNS: func(servers []string, privateDNSHost string) {
			tun.SetFallbackDNS(servers)
			if svc.UpdateAndroidNetwork(servers, privateDNSHost) {
				log.Printf("[glash-android] 更新底层物理网络 DNS (servers=%v, privateDNS=%q)", servers, privateDNSHost)
			}
		},
		OnShutdown: func() {
			requestShutdown("IPC SHUTDOWN")
		},
	})
	if err != nil {
		epCache.Close()
		svc.Shutdown()
		_ = ln.Close()
		log.Fatalf("[glash-android] 启动 TUN IPC 失败: %v", err)
	}

	if managedByAPK && isPipeOrSocket(os.Stdin) {
		go watchParentStdinEOF(os.Stdin, func() {
			requestShutdown("父进程 stdin 管道已关闭 (EOF)")
		})
	}

	bootNonce := strings.TrimSpace(os.Getenv("GLASH_ANDROID_NONCE"))
	apiServer := api.NewServer(svc)
	httpMux := newAndroidHTTPServer(svc, apiServer.Handler(), *webDistFlag, bootNonce, *mihomoBinFlag, configDir, dnsListen, tun)

	httpServer := &http.Server{
		Addr:              actualAddr,
		Handler:           httpMux,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("[glash-android] 控制面已就绪 http://%s (uiSource=%s)", actualAddr, httpMux.uiSource)
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	bootCtx, cancelBoot := context.WithTimeout(context.Background(), 3*time.Minute)
	bootDone := make(chan struct{})
	go func() {
		defer close(bootDone)
		if err := svc.Bootstrap(bootCtx); err != nil {
			log.Printf("[glash-android] 启动引导提示（控制面保持在线）: %v", err)
			svc.Audit().Error("bootstrap", "Android 启动引导失败（控制面保持在线）: "+err.Error())
		} else {
			log.Printf("[glash-android] 启动引导完成 (mode=%s)", svc.AppMode())
		}
		epCache.Refresh()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-sigCh:
		log.Printf("[glash-android] 收到系统信号 %s，正在优雅退出...", sig)
	case reason := <-shutdownReasonCh:
		log.Printf("[glash-android] 触发优雅退出 (%s)...", reason)
	case err := <-errCh:
		log.Printf("[glash-android] HTTP 服务异常退出: %v", err)
	}
	signal.Stop(sigCh)

	// 1. Cancel bootstrap and close IPC BEFORE detaching TUN so no racing ATTACH can mount after detach.
	cancelBoot()
	if tunIPC != nil {
		tunIPC.Close()
	}
	tun.Detach()
	epCache.Close()
	httpMux.Close()

	// 2. Wait briefly for Bootstrap to unwind so svc.Shutdown() never races with worker startup.
	select {
	case <-bootDone:
	case <-time.After(2 * time.Second):
		log.Printf("[glash-android] 等待启动引导取消超时，继续执行退出清理")
	}

	// 3. Shut down HTTP server and Glash/Mihomo supervisor cleanly.
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			_ = httpServer.Close()
		}
	}()
	go func() {
		defer wg.Done()
		svc.Shutdown()
	}()
	wg.Wait()
	log.Println("[glash-android] 已安全退出")
}

type cachedProxyEndpoint struct {
	ep        proxyEndpoint
	updatedAt int64 // unix nano
}

// proxyEndpointCache serves lock-free proxyEndpoint lookups on the TUN packet hot path
// via atomic.Pointer, updated on supervisor state transitions and a lightweight TTL fallback
// using svc.GetLiteStatus() (never svc.GetOverview() or diagnostics probing).
type proxyEndpointCache struct {
	svc        *app.Service
	ttl        time.Duration
	cached     atomic.Pointer[cachedProxyEndpoint]
	refreshing atomic.Bool
	unsubState func()
}

func newProxyEndpointCache(svc *app.Service, ttl time.Duration) *proxyEndpointCache {
	c := &proxyEndpointCache{
		svc: svc,
		ttl: ttl,
	}
	c.Refresh()
	if svc != nil && svc.Supervisor() != nil {
		c.unsubState = svc.Supervisor().AddStateListener(func(bool) {
			c.Refresh()
		})
	}
	return c
}

func (c *proxyEndpointCache) Close() {
	if c != nil && c.unsubState != nil {
		c.unsubState()
	}
}

func (c *proxyEndpointCache) Refresh() proxyEndpoint {
	ep := resolveLiveProxyEndpoint(c.svc)
	c.cached.Store(&cachedProxyEndpoint{
		ep:        ep,
		updatedAt: time.Now().UnixNano(),
	})
	return ep
}

func (c *proxyEndpointCache) Get() proxyEndpoint {
	now := time.Now().UnixNano()
	cur := c.cached.Load()
	if cur != nil && (c.ttl <= 0 || now-cur.updatedAt < int64(c.ttl)) {
		return cur.ep
	}
	if cur == nil {
		return c.Refresh()
	}
	if c.refreshing.CompareAndSwap(false, true) {
		defer c.refreshing.Store(false)
		return c.Refresh()
	}
	return cur.ep
}

func resolveLiveProxyEndpoint(svc *app.Service) proxyEndpoint {
	if svc == nil {
		return proxyEndpoint{}
	}
	return proxyEndpointFromLite(svc.GetLiteStatus())
}

func proxyEndpointFromLite(st app.LiteStatus) proxyEndpoint {
	ep := proxyEndpoint{
		Running: st.Running,
	}
	if !st.Running {
		return ep
	}
	socksPort := st.MixedPort
	if socksPort <= 0 {
		socksPort = st.SocksPort
	}
	if socksPort > 0 {
		ep.SocksAddr = net.JoinHostPort("127.0.0.1", strconv.Itoa(socksPort))
	}
	httpPort := st.MixedPort
	if httpPort <= 0 {
		httpPort = st.HTTPPort
	}
	if httpPort > 0 {
		ep.HTTPAddr = net.JoinHostPort("127.0.0.1", strconv.Itoa(httpPort))
	}
	if st.HasAuth {
		ep.Username = st.AuthUser
		ep.Password = st.AuthPass
	}
	return ep
}

func isPipeOrSocket(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	m := info.Mode()
	return m&os.ModeNamedPipe != 0 || m&os.ModeSocket != 0
}

func watchParentStdinEOF(r io.Reader, onEOF func()) {
	var buf [64]byte
	for {
		_, err := r.Read(buf[:])
		if err != nil {
			if onEOF != nil {
				onEOF()
			}
			return
		}
	}
}

func writeSelfPIDFile(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	_ = os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600)
}

func removeSelfPIDFile(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if strings.TrimSpace(string(raw)) == strconv.Itoa(os.Getpid()) {
		_ = os.Remove(path)
	}
}

func isExecutableFile(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

func listenLoopbackStrict(listenAddr string) (net.Listener, string, error) {
	addr := strings.TrimSpace(listenAddr)
	if addr == "" {
		addr = "127.0.0.1:19095"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, "", fmt.Errorf("listen %s: %w", addr, err)
	}
	return ln, ln.Addr().String(), nil
}

func pickFreeLoopbackAddr(preferredAddr string) string {
	addr := strings.TrimSpace(preferredAddr)
	if addr != "" {
		if ln, err := net.Listen("tcp", addr); err == nil {
			actual := ln.Addr().String()
			_ = ln.Close()
			return actual
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return preferredAddr
	}
	actual := ln.Addr().String()
	_ = ln.Close()
	return actual
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseCSVList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "-" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}
