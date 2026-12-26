package mihomo

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gangz1o/clash4docker/internal/memguard"
)

const (
	maxStderrLines       = 80
	crashWindowDuration  = 5 * time.Minute
	maxCrashesInWindow   = 5
	stableRunResetWindow = 2 * time.Minute
	defaultStartTimeout  = 25 * time.Second
)

var defaultRestartBackoffs = []time.Duration{
	1 * time.Second,
	2 * time.Second,
	5 * time.Second,
	15 * time.Second,
	30 * time.Second,
}

type Status struct {
	Running           bool      `json:"running"`
	PID               int       `json:"pid"`
	Version           string    `json:"version"`
	Variant           string    `json:"variant,omitempty"`
	StartedAt         time.Time `json:"startedAt,omitempty"`
	LastError         string    `json:"lastError,omitempty"`
	RestartCount      int       `json:"restartCount"`
	ManualStopped     bool      `json:"manualStopped"`
	AutoRestartPaused bool      `json:"autoRestartPaused"`
	RecentStderr      []string  `json:"recentStderr,omitempty"`
}

type SupervisorConfig struct {
	BinaryPath     string
	ConfigDir      string
	ConfigFile     string
	PIDFile        string
	InternalCtl    string
	InternalSecret string
	SafePaths      string
	StartTimeout   time.Duration // Optional readiness timeout override (default 25s or GLASH_START_TIMEOUT)
	DisableAutoRun bool          // Optional override for deterministic unit tests
	Backoffs       []time.Duration
	OnEvent        func(level, message string)
	OnStarted      func(ctx context.Context, reason string)
	OnCrash        func(reason string, paused bool, recentStderr []string)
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

	manualStopped     bool
	restartCount      int
	autoRestartPaused bool
	crashTimes        []time.Time
	autoCancel        context.CancelFunc
	stderr            *stderrRing
}

func NewSupervisor(cfg SupervisorConfig) *Supervisor {
	if len(cfg.Backoffs) == 0 {
		cfg.Backoffs = defaultRestartBackoffs
	}
	return &Supervisor{
		cfg:    cfg,
		client: NewClient(cfg.InternalCtl, cfg.InternalSecret),
		stderr: newStderrRing(maxStderrLines),
	}
}

func (s *Supervisor) Client() *Client { return s.client }

func (s *Supervisor) SetHooks(
	onStarted func(ctx context.Context, reason string),
	onCrash func(reason string, paused bool, recentStderr []string),
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.OnStarted = onStarted
	s.cfg.OnCrash = onCrash
}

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
		Running:           s.running,
		PID:               s.pid,
		Version:           s.version,
		StartedAt:         s.started,
		LastError:         s.lastErr,
		RestartCount:      s.restartCount,
		ManualStopped:     s.manualStopped,
		AutoRestartPaused: s.autoRestartPaused,
		RecentStderr:      s.stderr.Lines(),
	}
}

func (s *Supervisor) startTimeout() time.Duration {
	if s.cfg.StartTimeout > 0 {
		return s.cfg.StartTimeout
	}
	if raw := strings.TrimSpace(os.Getenv("GLASH_START_TIMEOUT")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			return d
		}
		if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return defaultStartTimeout
}

func (s *Supervisor) Start(ctx context.Context) error {
	_, err := s.startInternal(ctx, "start", false)
	return err
}

// startInternal launches Mihomo and waits until its internal controller responds.
// watchHandled is true when the child exited on its own after watchProcess took ownership
// (meaning watchProcess has already handled crash notification / auto-restart scheduling).
func (s *Supervisor) startInternal(ctx context.Context, reason string, isAutoRestart bool) (bool, error) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return false, nil
	}
	if !isAutoRestart && s.autoCancel != nil {
		s.autoCancel()
		s.autoCancel = nil
	}
	s.stopping = false
	s.manualStopped = false
	if !isAutoRestart {
		s.autoRestartPaused = false
		s.crashTimes = nil
	}
	s.stderr.Reset()

	args := []string{
		"-d", s.cfg.ConfigDir,
		"-f", s.cfg.ConfigFile,
		"-ext-ctl", s.cfg.InternalCtl,
		"-secret", s.cfg.InternalSecret,
	}
	cmd := exec.Command(s.cfg.BinaryPath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout = io.MultiWriter(os.Stdout, s.stderr)
	cmd.Stderr = io.MultiWriter(os.Stderr, s.stderr)
	env := memguard.MihomoEnv(os.Environ())
	if s.cfg.SafePaths != "" {
		env = append(env, "SAFE_PATHS="+s.cfg.SafePaths)
	}
	cmd.Env = env

	if err := cmd.Start(); err != nil {
		s.lastErr = err.Error()
		s.mu.Unlock()
		return false, fmt.Errorf("启动 mihomo 失败: %w", err)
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

	// Wait for Mihomo's internal controller to respond (default 25s, configurable via GLASH_START_TIMEOUT).
	timeout := s.startTimeout()
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		info, err := s.client.Version(waitCtx)
		if err == nil {
			s.mu.Lock()
			s.version = info.Version
			pid := s.pid
			onStarted := s.cfg.OnStarted
			s.mu.Unlock()
			s.emit("info", fmt.Sprintf("Mihomo 已启动 (PID %d, %s)", pid, info.Version))
			if onStarted != nil {
				go onStarted(context.Background(), reason)
			}
			return false, nil
		}
		select {
		case <-doneCh:
			s.mu.Lock()
			errMsg := s.lastErr
			tail := s.stderr.LastNonEmpty()
			s.mu.Unlock()
			if tail != "" && !strings.Contains(errMsg, tail) {
				errMsg = strings.TrimSpace(errMsg + " | " + tail)
			}
			if errMsg == "" {
				errMsg = "mihomo 进程在启动阶段退出"
			}
			return true, fmt.Errorf("%s", errMsg)
		case <-waitCtx.Done():
			// Reap the half-started child process so callers never observe a split-brain running state.
			reaped := s.reapProcess(cmd, doneCh)
			timeoutErr := fmt.Errorf("等待 Mihomo Controller 就绪超时 (%v): %w", timeout, err)
			s.mu.Lock()
			s.lastErr = timeoutErr.Error()
			s.mu.Unlock()
			return !reaped, timeoutErr
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// reapProcess terminates and waits for a specific child process without marking manualStopped.
// It returns true if this call took ownership of stopping cmd (so watchProcess suppressed auto-restart).
func (s *Supervisor) reapProcess(cmd *exec.Cmd, doneCh chan struct{}) bool {
	s.mu.Lock()
	if s.cmd != cmd || cmd == nil || cmd.Process == nil {
		s.mu.Unlock()
		<-doneCh
		return false
	}
	s.stopping = true
	proc := cmd.Process
	s.mu.Unlock()

	signalProcessGroup(proc, syscall.SIGTERM)
	select {
	case <-doneCh:
	case <-time.After(5 * time.Second):
		signalProcessGroup(proc, syscall.SIGKILL)
		<-doneCh
	}

	s.mu.Lock()
	if s.cmd == cmd {
		s.running = false
		s.pid = 0
		s.cmd = nil
	}
	s.stopping = false
	s.mu.Unlock()
	return true
}

func (s *Supervisor) watchProcess(cmd *exec.Cmd, doneCh chan struct{}) {
	err := cmd.Wait()

	s.mu.Lock()
	wasStopping := s.stopping
	uptime := time.Since(s.started)
	if s.cmd == cmd {
		s.running = false
		s.pid = 0
		s.cmd = nil
		if err != nil && !wasStopping {
			s.lastErr = err.Error()
			if tail := s.stderr.LastNonEmpty(); tail != "" {
				s.lastErr = fmt.Sprintf("%v (%s)", err, tail)
			}
		}
		if s.cfg.PIDFile != "" {
			_ = os.Remove(s.cfg.PIDFile)
		}
	}
	disableAuto := s.cfg.DisableAutoRun
	onCrash := s.cfg.OnCrash
	recentStderr := s.stderr.Lines()
	errText := s.lastErr
	s.mu.Unlock()

	// Close doneCh only after state cleanup completes under lock so Stop()/reapProcess()
	// never race with watchProcess reading s.stopping or resetting s.running/s.cmd/s.pid.
	close(doneCh)

	if wasStopping {
		return
	}

	reason := "Mihomo 进程意外退出"
	if err != nil {
		reason = fmt.Sprintf("Mihomo 异常退出: %v", err)
		if errText != "" {
			reason = "Mihomo 异常退出: " + errText
		}
		s.emit("error", reason)
	} else {
		s.emit("warn", reason)
	}

	if disableAuto {
		if onCrash != nil {
			go onCrash(reason, false, recentStderr)
		}
		return
	}

	s.scheduleAutoRestart(reason, uptime, recentStderr, onCrash)
}

func (s *Supervisor) scheduleAutoRestart(
	reason string,
	uptime time.Duration,
	recentStderr []string,
	onCrash func(reason string, paused bool, recentStderr []string),
) {
	now := time.Now().UTC()

	s.mu.Lock()
	if s.stopping || s.manualStopped {
		s.mu.Unlock()
		return
	}
	// Reset crash window if the process previously stayed healthy for a sustained period.
	if uptime >= stableRunResetWindow {
		s.crashTimes = nil
	}
	cutoff := now.Add(-crashWindowDuration)
	kept := make([]time.Time, 0, len(s.crashTimes)+1)
	for _, ts := range s.crashTimes {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	kept = append(kept, now)
	s.crashTimes = kept

	if len(kept) >= maxCrashesInWindow {
		s.autoRestartPaused = true
		s.mu.Unlock()
		s.emit("error", fmt.Sprintf("Mihomo 在 %v 内连续异常退出 %d 次，已触发熔断暂停自动拉起", crashWindowDuration, len(kept)))
		if onCrash != nil {
			go onCrash(reason, true, recentStderr)
		}
		return
	}

	idx := len(kept) - 1
	if idx >= len(s.cfg.Backoffs) {
		idx = len(s.cfg.Backoffs) - 1
	}
	delay := s.cfg.Backoffs[idx]
	if s.autoCancel != nil {
		s.autoCancel()
	}
	autoCtx, cancel := context.WithCancel(context.Background())
	s.autoCancel = cancel
	attemptNo := len(kept)
	s.mu.Unlock()

	if onCrash != nil {
		go onCrash(reason, false, recentStderr)
	}
	s.emit("warn", fmt.Sprintf("将在 %v 后自动拉起 Mihomo（第 %d/%d 次守护尝试）", delay, attemptNo, maxCrashesInWindow))

	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-autoCtx.Done():
			return
		case <-timer.C:
		}

		s.mu.Lock()
		if s.stopping || s.manualStopped || s.running {
			s.mu.Unlock()
			return
		}
		s.restartCount++
		s.mu.Unlock()

		startCtx, startCancel := context.WithTimeout(autoCtx, s.startTimeout()+5*time.Second)
		defer startCancel()
		watchHandled, err := s.startInternal(startCtx, "auto-restart", true)
		if err != nil {
			s.emit("error", fmt.Sprintf("Mihomo 自动拉起失败: %v", err))
			if !watchHandled && autoCtx.Err() == nil {
				s.scheduleAutoRestart(err.Error(), 0, s.stderr.Lines(), onCrash)
			}
		}
	}()
}

func (s *Supervisor) Stop() error {
	s.mu.Lock()
	if s.autoCancel != nil {
		s.autoCancel()
		s.autoCancel = nil
	}
	s.manualStopped = true
	if !s.running || s.cmd == nil || s.cmd.Process == nil {
		s.mu.Unlock()
		return nil
	}
	s.stopping = true
	proc := s.cmd.Process
	doneCh := s.doneCh
	s.mu.Unlock()

	signalProcessGroup(proc, syscall.SIGTERM)
	select {
	case <-doneCh:
	case <-time.After(8 * time.Second):
		signalProcessGroup(proc, syscall.SIGKILL)
		<-doneCh
	}
	s.emit("info", "Mihomo 已停止")
	return nil
}

func signalProcessGroup(proc *os.Process, sig syscall.Signal) {
	if proc == nil {
		return
	}
	if err := syscall.Kill(-proc.Pid, sig); err != nil {
		_ = proc.Signal(sig)
	}
}

func (s *Supervisor) Restart(ctx context.Context) error {
	if err := s.Stop(); err != nil {
		return err
	}
	_, err := s.startInternal(ctx, "restart", false)
	return err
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
	s.mu.Lock()
	onStarted := s.cfg.OnStarted
	s.mu.Unlock()
	if onStarted != nil {
		go onStarted(context.Background(), "reload")
	}
	return nil
}

func (s *Supervisor) emit(level, msg string) {
	if s.cfg.OnEvent != nil {
		s.cfg.OnEvent(level, msg)
	}
}

// stderrRing captures the most recent N lines written to Mihomo's stderr.
type stderrRing struct {
	mu      sync.Mutex
	max     int
	lines   []string
	partial bytes.Buffer
}

func newStderrRing(max int) *stderrRing {
	return &stderrRing{max: max, lines: make([]string, 0, max)}
}

func (r *stderrRing) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = r.lines[:0]
	r.partial.Reset()
}

func (r *stderrRing) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rem := p
	for len(rem) > 0 {
		nl := bytes.IndexByte(rem, '\n')
		if nl < 0 {
			if space := 1024 - r.partial.Len(); space > 0 {
				if len(rem) > space {
					rem = rem[:space]
				}
				r.partial.Write(rem)
			}
			break
		}
		chunk := rem[:nl]
		if space := 1024 - r.partial.Len(); space > 0 && len(chunk) > 0 {
			if len(chunk) > space {
				chunk = chunk[:space]
			}
			r.partial.Write(chunk)
		}
		r.pushLineLocked(strings.TrimRight(r.partial.String(), "\r"))
		r.partial.Reset()
		rem = rem[nl+1:]
	}
	return len(p), nil
}

func (r *stderrRing) pushLineLocked(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	if len(r.lines) >= r.max {
		copy(r.lines, r.lines[1:])
		r.lines[len(r.lines)-1] = line
	} else {
		r.lines = append(r.lines, line)
	}
}

func (r *stderrRing) Lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.lines))
	copy(out, r.lines)
	if rem := strings.TrimSpace(r.partial.String()); rem != "" {
		out = append(out, rem)
	}
	return out
}

func (r *stderrRing) LastNonEmpty() string {
	lines := r.Lines()
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}
