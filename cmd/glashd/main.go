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
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gangz1o/clash4docker/internal/api"
	"github.com/gangz1o/clash4docker/internal/app"
)

var version = "3.2.0"

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe local glashd /healthz endpoint and exit")
	flag.Parse()

	if *healthcheck {
		os.Exit(runHealthcheck())
	}

	log.SetFlags(log.LstdFlags)

	listenAddr := envOrDefault("GLASH_LISTEN", ":9090")
	configDir := envOrDefault("CONFIG_DIR", envOrDefault("MIHOMO_CONFIG_DIR", "/root/.config/mihomo"))
	geodataDir := envOrDefault("GEODATA_DIR", "/app/geodata")
	hooksDir := envOrDefault("HOOK_DIR", "/app/hooks.d")
	mihomoBin := envOrDefault("MIHOMO_BIN", "/app/mihomo")
	pidFile := envOrDefault("PID_FILE", "/var/run/mihomo.pid")
	internalCtl := envOrDefault("GLASH_INTERNAL_CTL", app.DefaultInternalCtl)

	svc, err := app.NewService(app.Options{
		ConfigDir:   configDir,
		GeodataDir:  geodataDir,
		HooksDir:    hooksDir,
		MihomoBin:   mihomoBin,
		PIDFile:     pidFile,
		InternalCtl: internalCtl,
	}, version)
	if err != nil {
		log.Fatalf("[glashd] 初始化失败: %v", err)
	}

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
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	select {
	case sig := <-sigCh:
		log.Printf("[glashd] 收到信号 %s，正在优雅关闭...", sig)
	case err := <-errCh:
		log.Printf("[glashd] HTTP 服务异常退出: %v", err)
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
	log.Println("[glashd] 已退出")
}

func runHealthcheck() int {
	listenAddr := envOrDefault("GLASH_LISTEN", ":9090")
	targets := healthcheckTargets(listenAddr)
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy: nil, // Never let HTTP_PROXY/HTTPS_PROXY hijack local health probes.
		},
	}

	var lastErr error
	for _, target := range targets {
		url := fmt.Sprintf("http://%s/healthz", target)
		resp, err := client.Get(url)
		if err != nil {
			lastErr = err
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return 0
		}
		lastErr = fmt.Errorf("%s -> HTTP %d: %s", url, resp.StatusCode, strings.TrimSpace(string(body)))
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
