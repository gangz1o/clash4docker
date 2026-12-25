package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gangz1o/clash4docker/internal/api"
	"github.com/gangz1o/clash4docker/internal/app"
)

var version = "3.0.0"

func main() {
	log.SetFlags(log.LstdFlags)

	listenAddr := envOrDefault("GLASH_LISTEN", "0.0.0.0:9090")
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

	bootCtx, cancelBoot := context.WithTimeout(context.Background(), 3*time.Minute)
	if err := svc.Bootstrap(bootCtx); err != nil {
		cancelBoot()
		log.Fatalf("[glashd] 启动引导失败: %v", err)
	}
	cancelBoot()

	httpServer := &http.Server{
		Addr:              listenAddr,
		Handler:           api.NewServer(svc).Handler(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("[glashd] v%s 已监听 %s (mode=%s)", version, listenAddr, svc.AppMode())
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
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

	shutCtx, cancelShut := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShut()
	_ = httpServer.Shutdown(shutCtx)
	svc.Shutdown()
	log.Println("[glashd] 已退出")
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
