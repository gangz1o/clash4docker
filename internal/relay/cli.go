package relay

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/gangz1o/clash4docker/internal/memguard"
)

// RunServerCLI runs the standalone or `glashd relay-server` VPS relay daemon and returns an exit code.
func RunServerCLI(args []string) int {
	fs := flag.NewFlagSet("relay-server", flag.ContinueOnError)
	listen := fs.String("listen", ":9443", "TLS control/data listen address (e.g. :9443)")
	token := fs.String("token", os.Getenv("GLASH_RELAY_TOKEN"), "Shared authentication token (or env GLASH_RELAY_TOKEN)")
	allowPorts := fs.String("allow-ports", "20000-29999", "Allowed remote port range MIN-MAX")
	bindHost := fs.String("bind", "", "Bind host for mapped tunnel ports (default dual-stack empty, or 0.0.0.0)")
	certFile := fs.String("cert", "", "Optional TLS certificate PEM path")
	keyFile := fs.String("key", "", "Optional TLS private key PEM path")
	dataDir := fs.String("data-dir", "", "Directory to persist auto-generated self-signed TLS certificate")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	budget := memguard.Init()
	log.Printf("[glash-relay] %s", budget.Summary())
	watchdogCtx, cancelWatchdog := context.WithCancel(context.Background())
	defer cancelWatchdog()
	memguard.StartWatchdog(watchdogCtx)
	defer memguard.StopWatchdog()

	minPort, maxPort, err := parsePortRange(*allowPorts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[glash-relay] --allow-ports 无效: %v\n", err)
		return 2
	}
	srv, err := NewServer(ServerConfig{
		ListenAddr: *listen,
		Token:      strings.TrimSpace(*token),
		MinPort:    minPort,
		MaxPort:    maxPort,
		BindHost:   strings.TrimSpace(*bindHost),
		CertFile:   strings.TrimSpace(*certFile),
		KeyFile:    strings.TrimSpace(*keyFile),
		DataDir:    strings.TrimSpace(*dataDir),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[glash-relay] 初始化失败: %v\n", err)
		return 1
	}
	if err := srv.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "[glash-relay] 启动监听失败: %v\n", err)
		return 1
	}
	log.Printf("[glash-relay] 已监听 %s（允许映射端口 %d-%d）", srv.Addr(), minPort, maxPort)
	log.Printf("[glash-relay] TLS 证书 SHA-256 指纹（请复制到 glash 回家网关中继设置中钉扎）:")
	log.Printf("[glash-relay] %s", srv.CertFingerprint())

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	log.Printf("[glash-relay] 收到信号 %s，正在优雅退出...", sig)
	_ = srv.Close()
	return 0
}

func parsePortRange(raw string) (int, int, error) {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "-") {
		p, err := strconv.Atoi(s)
		if err != nil || p < 1 || p > 65535 {
			return 0, 0, fmt.Errorf("invalid port %q", raw)
		}
		return p, p, nil
	}
	parts := strings.SplitN(s, "-", 2)
	minP, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	maxP, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || minP < 1 || maxP > 65535 || minP > maxP {
		return 0, 0, fmt.Errorf("invalid port range %q", raw)
	}
	return minP, maxP, nil
}
