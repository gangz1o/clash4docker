package mihomo

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/memguard"
)

func (s *Supervisor) Start(ctx context.Context) error {
	_, err := s.startInternal(ctx, "start", false)
	return err
}

// startInternal launches Mihomo and waits until its internal controller responds.
// watchHandled is true when the child exited on its own after handleProcessExit took ownership
// (meaning handleProcessExit has already handled crash notification / auto-restart scheduling).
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

	cmd := s.buildMihomoCmd()
	doneCh, err := s.spawnManagedChildLocked(cmd)
	if err != nil {
		s.lastErr = err.Error()
		s.mu.Unlock()
		return false, fmt.Errorf("启动 mihomo 失败: %w", err)
	}

	s.cmd = cmd
	s.pid = cmd.Process.Pid
	s.running = true
	s.started = time.Now().UTC()
	s.lastErr = ""
	s.doneCh = doneCh

	if s.cfg.PIDFile != "" {
		_ = os.MkdirAll(filepath.Dir(s.cfg.PIDFile), 0o755)
		_ = os.WriteFile(s.cfg.PIDFile, []byte(strconv.Itoa(s.pid)+"\n"), 0o644)
	}
	s.mu.Unlock()

	return s.waitForControllerReady(ctx, cmd, doneCh, reason)
}

func (s *Supervisor) buildMihomoCmd() *exec.Cmd {
	args := []string{
		"-d", s.cfg.ConfigDir,
		"-f", s.cfg.ConfigFile,
		"-ext-ctl", s.cfg.InternalCtl,
		"-secret", s.cfg.InternalSecret,
	}
	cmd := exec.Command(s.cfg.BinaryPath, args...)
	configureChildProcess(cmd)
	if shouldTeeMihomoStdio() {
		cmd.Stdout = io.MultiWriter(os.Stdout, s.stderr)
		cmd.Stderr = io.MultiWriter(os.Stderr, s.stderr)
	} else {
		cmd.Stdout = s.stderr
		cmd.Stderr = s.stderr
	}
	env := memguard.MihomoEnv(os.Environ())
	if s.cfg.SafePaths != "" {
		env = append(env, "SAFE_PATHS="+s.cfg.SafePaths)
	}
	cmd.Env = env
	return cmd
}

// spawnManagedChildLocked starts cmd on an OS-locked thread (required on Linux/Android for Pdeathsig)
// and keeps that same goroutine/thread blocked on cmd.Wait() until the child exits.
func (s *Supervisor) spawnManagedChildLocked(cmd *exec.Cmd) (chan struct{}, error) {
	startCh := make(chan error, 1)
	doneCh := make(chan struct{})
	go func() {
		if needsLockedSpawnThread {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
		}
		startErr := cmd.Start()
		startCh <- startErr
		if startErr != nil {
			return
		}
		waitErr := cmd.Wait()
		s.handleProcessExit(cmd, doneCh, waitErr)
	}()
	if err := <-startCh; err != nil {
		return nil, err
	}
	return doneCh, nil
}

func (s *Supervisor) waitForControllerReady(ctx context.Context, cmd *exec.Cmd, doneCh chan struct{}, reason string) (bool, error) {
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
			baseCtx := s.baseCtx()
			stateCBs := s.collectStateCallbacksLocked(true)
			s.mu.Unlock()
			dispatchStateCallbacks(stateCBs, true)
			s.emit("info", fmt.Sprintf("Mihomo 已启动 (PID %d, %s)", pid, info.Version))
			if onStarted != nil {
				go onStarted(baseCtx, reason)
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
// It returns true if this call took ownership of stopping cmd (so handleProcessExit suppressed auto-restart).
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

	terminateProcessGroup(proc, true)
	select {
	case <-doneCh:
	case <-time.After(5 * time.Second):
		terminateProcessGroup(proc, false)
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

func (s *Supervisor) handleProcessExit(cmd *exec.Cmd, doneCh chan struct{}, err error) {
	s.mu.Lock()
	wasStopping := s.stopping
	uptime := time.Since(s.started)
	var stateCBs []func(bool)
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
		stateCBs = s.collectStateCallbacksLocked(false)
	}
	disableAuto := s.cfg.DisableAutoRun
	onCrash := s.cfg.OnCrash
	recentStderr := s.stderr.Lines()
	errText := s.lastErr
	s.mu.Unlock()

	// Close doneCh only after state cleanup completes under lock so Stop()/reapProcess()
	// never race with handleProcessExit reading s.stopping or resetting s.running/s.cmd/s.pid.
	close(doneCh)
	dispatchStateCallbacks(stateCBs, false)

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
	autoCtx, cancel := context.WithCancel(s.baseCtx())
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

	terminateProcessGroup(proc, true)
	select {
	case <-doneCh:
	case <-time.After(8 * time.Second):
		terminateProcessGroup(proc, false)
		<-doneCh
	}
	s.emit("info", "Mihomo 已停止")
	return nil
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
	baseCtx := s.baseCtx()
	s.mu.Unlock()
	if onStarted != nil {
		go onStarted(baseCtx, "reload")
	}
	return nil
}
