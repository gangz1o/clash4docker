package mihomo

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

type Status struct {
	Running   bool      `json:"running"`
	PID       int       `json:"pid"`
	Version   string    `json:"version"`
	Variant   string    `json:"variant,omitempty"`
	StartedAt time.Time `json:"startedAt,omitempty"`
	LastError string    `json:"lastError,omitempty"`
}

type SupervisorConfig struct {
	BinaryPath     string
	ConfigDir      string
	ConfigFile     string
	PIDFile        string
	InternalCtl    string
	InternalSecret string
	SafePaths      string
	OnEvent        func(level, message string)
}

type Supervisor struct {
	mu       sync.Mutex
	cfg      SupervisorConfig
	client   *Client
	cmd      *exec.Cmd
	running  bool
	pid      int
	version  string
	started  time.Time
	lastErr  string
	stopping bool
	doneCh   chan struct{}
}

func NewSupervisor(cfg SupervisorConfig) *Supervisor {
	return &Supervisor{
		cfg:    cfg,
		client: NewClient(cfg.InternalCtl, cfg.InternalSecret),
	}
}

func (s *Supervisor) Client() *Client { return s.client }

func (s *Supervisor) BinaryPath() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.BinaryPath
}

func (s *Supervisor) SetBinaryPath(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.BinaryPath = path
}

func (s *Supervisor) SetKnownVersion(version string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if version != "" {
		s.version = version
	}
}

func (s *Supervisor) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{
		Running:   s.running,
		PID:       s.pid,
		Version:   s.version,
		StartedAt: s.started,
		LastError: s.lastErr,
	}
}

func (s *Supervisor) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	s.stopping = false

	args := []string{
		"-d", s.cfg.ConfigDir,
		"-f", s.cfg.ConfigFile,
		"-ext-ctl", s.cfg.InternalCtl,
		"-secret", s.cfg.InternalSecret,
	}
	cmd := exec.Command(s.cfg.BinaryPath, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	env := os.Environ()
	if s.cfg.SafePaths != "" {
		env = append(env, "SAFE_PATHS="+s.cfg.SafePaths)
	}
	cmd.Env = env

	if err := cmd.Start(); err != nil {
		s.lastErr = err.Error()
		s.mu.Unlock()
		return fmt.Errorf("启动 mihomo 失败: %w", err)
	}

	s.cmd = cmd
	s.pid = cmd.Process.Pid
	s.running = true
	s.started = time.Now().UTC()
	s.lastErr = ""
	doneCh := make(chan struct{})
	s.doneCh = doneCh

	if s.cfg.PIDFile != "" {
		_ = os.MkdirAll(filepath.Dir(s.cfg.PIDFile), 0o755)
		_ = os.WriteFile(s.cfg.PIDFile, []byte(strconv.Itoa(s.pid)+"\n"), 0o644)
	}
	s.mu.Unlock()

	go s.watchProcess(cmd, doneCh)

	// Wait up to 8s for Mihomo's internal controller to respond.
	waitCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for {
		info, err := s.client.Version(waitCtx)
		if err == nil {
			s.mu.Lock()
			s.version = info.Version
			s.mu.Unlock()
			s.emit("info", fmt.Sprintf("Mihomo 已启动 (PID %d, %s)", s.pid, info.Version))
			return nil
		}
		select {
		case <-doneCh:
			s.mu.Lock()
			errMsg := s.lastErr
			s.mu.Unlock()
			if errMsg == "" {
				errMsg = "mihomo 进程在启动阶段退出"
			}
			return fmt.Errorf("%s", errMsg)
		case <-waitCtx.Done():
			return fmt.Errorf("等待 Mihomo Controller 就绪超时: %w", err)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (s *Supervisor) watchProcess(cmd *exec.Cmd, doneCh chan struct{}) {
	err := cmd.Wait()
	close(doneCh)

	s.mu.Lock()
	wasStopping := s.stopping
	if s.cmd == cmd {
		s.running = false
		s.pid = 0
		s.cmd = nil
		if err != nil && !wasStopping {
			s.lastErr = err.Error()
		}
	}
	if s.cfg.PIDFile != "" {
		_ = os.Remove(s.cfg.PIDFile)
	}
	s.mu.Unlock()

	if !wasStopping {
		if err != nil {
			s.emit("error", fmt.Sprintf("Mihomo 异常退出: %v", err))
		} else {
			s.emit("warn", "Mihomo 进程已退出")
		}
	}
}

func (s *Supervisor) Stop() error {
	s.mu.Lock()
	if !s.running || s.cmd == nil || s.cmd.Process == nil {
		s.mu.Unlock()
		return nil
	}
	s.stopping = true
	proc := s.cmd.Process
	doneCh := s.doneCh
	s.mu.Unlock()

	_ = proc.Signal(syscall.SIGTERM)
	select {
	case <-doneCh:
	case <-time.After(8 * time.Second):
		_ = proc.Signal(syscall.SIGKILL)
		<-doneCh
	}
	s.emit("info", "Mihomo 已停止")
	return nil
}

func (s *Supervisor) Restart(ctx context.Context) error {
	if err := s.Stop(); err != nil {
		return err
	}
	return s.Start(ctx)
}

func (s *Supervisor) Reload(ctx context.Context) error {
	if err := s.client.ReloadConfig(ctx, s.cfg.ConfigFile); err != nil {
		return err
	}
	if info, err := s.client.Version(ctx); err == nil {
		s.mu.Lock()
		s.version = info.Version
		s.mu.Unlock()
	}
	return nil
}

func (s *Supervisor) emit(level, msg string) {
	if s.cfg.OnEvent != nil {
		s.cfg.OnEvent(level, msg)
	}
}
