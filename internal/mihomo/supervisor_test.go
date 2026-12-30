package mihomo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSupervisorStderrRingAndAutoRestartCircuitBreaker(t *testing.T) {
	ring := newStderrRing(3)
	_, _ = ring.Write([]byte("line1\nline2\nline3\nline4\n"))
	lines := ring.Lines()
	if len(lines) != 3 || lines[0] != "line2" || lines[2] != "line4" {
		t.Fatalf("unexpected ring buffer lines: %v", lines)
	}

	// Mock Mihomo controller API so Start() succeeds immediately while the child script exits shortly after.
	ctl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(VersionInfo{Version: "v1.19.33", Meta: true})
	}))
	defer ctl.Close()

	dir := t.TempDir()
	fakeBin := filepath.Join(dir, "fake-mihomo.sh")
	script := "#!/bin/sh\necho 'simulated crash error' >&2\nsleep 0.08\nexit 1\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}

	var crashCount atomic.Int32
	var pausedSeen atomic.Bool

	sup := NewSupervisor(SupervisorConfig{
		BinaryPath:  fakeBin,
		ConfigDir:   dir,
		ConfigFile:  filepath.Join(dir, "config.yaml"),
		InternalCtl: ctl.URL,
		Backoffs:    []time.Duration{20 * time.Millisecond, 20 * time.Millisecond},
		OnCrash: func(_ string, paused bool, stderr []string) {
			crashCount.Add(1)
			if paused {
				pausedSeen.Store(true)
			}
			if len(stderr) == 0 || !strings.Contains(stderr[len(stderr)-1], "simulated crash error") {
				t.Errorf("expected captured stderr, got %v", stderr)
			}
		},
	})
	defer func() { _ = sup.Stop() }()

	if err := sup.Start(context.Background()); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Wait for circuit breaker (5 crashes in window) to trip cleanly.
	deadline := time.Now().Add(8 * time.Second)
	for !pausedSeen.Load() && time.Now().Before(deadline) {
		time.Sleep(40 * time.Millisecond)
	}
	if !pausedSeen.Load() {
		t.Fatalf("expected auto-restart circuit breaker to pause, crashes=%d status=%+v", crashCount.Load(), sup.Status())
	}
	st := sup.Status()
	if !st.AutoRestartPaused || st.RestartCount == 0 {
		t.Fatalf("expected AutoRestartPaused=true and RestartCount>0, got %+v", st)
	}
}

func TestSupervisorNoDoubleCountOnStartupCrashAndCapturesStdout(t *testing.T) {
	// Controller always fails (500) so the child exits during startup readiness polling.
	ctl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ctl.Close()

	dir := t.TempDir()
	fakeBin := filepath.Join(dir, "crash-on-start.sh")
	// Write crash details to stdout to verify stdout is also captured in the ring buffer.
	script := "#!/bin/sh\necho 'fatal stdout message'\nexit 1\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}

	var crashCount atomic.Int32
	var pausedSeen atomic.Bool

	sup := NewSupervisor(SupervisorConfig{
		BinaryPath:   fakeBin,
		ConfigDir:    dir,
		ConfigFile:   filepath.Join(dir, "config.yaml"),
		InternalCtl:  ctl.URL,
		StartTimeout: 2 * time.Second,
		Backoffs:     []time.Duration{15 * time.Millisecond, 15 * time.Millisecond},
		OnCrash: func(_ string, paused bool, logs []string) {
			crashCount.Add(1)
			if paused {
				pausedSeen.Store(true)
			}
			joined := strings.Join(logs, "\n")
			if !strings.Contains(joined, "fatal stdout message") {
				t.Errorf("expected stdout to be captured in ring buffer, got %v", logs)
			}
		},
	})
	defer func() { _ = sup.Stop() }()

	if err := sup.Start(context.Background()); err == nil {
		t.Fatal("expected Start to fail for immediately crashing process")
	}

	deadline := time.Now().Add(8 * time.Second)
	for !pausedSeen.Load() && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	if !pausedSeen.Load() {
		t.Fatalf("expected circuit breaker to trip, crashes=%d status=%+v", crashCount.Load(), sup.Status())
	}

	// With maxCrashesInWindow=5: 1 initial crash + 4 auto-restart attempts = 5 total crashes (never double-counted).
	st := sup.Status()
	if st.RestartCount != maxCrashesInWindow-1 {
		t.Fatalf("expected exactly %d auto-restarts before tripping breaker (no double-count), got %d (crashes=%d)",
			maxCrashesInWindow-1, st.RestartCount, crashCount.Load())
	}
	if got := crashCount.Load(); got != maxCrashesInWindow {
		t.Fatalf("expected exactly %d OnCrash callbacks, got %d", maxCrashesInWindow, got)
	}
}

func TestSupervisorStartTimeoutReapsChildProcess(t *testing.T) {
	// Controller never becomes ready (returns 503).
	ctl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer ctl.Close()

	dir := t.TempDir()
	pidFile := filepath.Join(dir, "mihomo.pid")
	fakeBin := filepath.Join(dir, "hang-mihomo.sh")
	script := "#!/bin/sh\nsleep 30\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}

	sup := NewSupervisor(SupervisorConfig{
		BinaryPath:     fakeBin,
		ConfigDir:      dir,
		ConfigFile:     filepath.Join(dir, "config.yaml"),
		PIDFile:        pidFile,
		InternalCtl:    ctl.URL,
		StartTimeout:   350 * time.Millisecond,
		DisableAutoRun: true,
	})
	defer func() { _ = sup.Stop() }()

	err := sup.Start(context.Background())
	if err == nil {
		t.Fatal("expected readiness timeout error")
	}
	if !strings.Contains(err.Error(), "超时") {
		t.Fatalf("expected timeout error message, got: %v", err)
	}

	st := sup.Status()
	if st.Running || st.PID != 0 {
		t.Fatalf("expected child to be reaped and state reset after timeout, got %+v", st)
	}
	if _, statErr := os.Stat(pidFile); !os.IsNotExist(statErr) {
		t.Fatalf("expected PID file to be cleaned up after reap, stat err=%v", statErr)
	}
}

func TestSupervisorStartTimeoutEnvOverride(t *testing.T) {
	t.Setenv("GLASH_START_TIMEOUT", "42s")
	sup := NewSupervisor(SupervisorConfig{InternalCtl: "127.0.0.1:19090"})
	if got := sup.startTimeout(); got != 42*time.Second {
		t.Fatalf("expected 42s from GLASH_START_TIMEOUT, got %v", got)
	}

	t.Setenv("GLASH_START_TIMEOUT", "35")
	if got := sup.startTimeout(); got != 35*time.Second {
		t.Fatalf("expected 35s from integer GLASH_START_TIMEOUT, got %v", got)
	}
}

func TestSupervisorLockedSpawnStartStopAndStateListener(t *testing.T) {
	t.Setenv("GLASH_LOG_MIHOMO_STDIO", "0")
	ctl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(VersionInfo{Version: "v1.19.33", Meta: true})
	}))
	defer ctl.Close()

	dir := t.TempDir()
	fakeBin := filepath.Join(dir, "long-mihomo.sh")
	script := "#!/bin/sh\necho 'ready-line' >&2\ntrap 'exit 0' TERM INT\nwhile true; do sleep 0.05; done\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}

	var mu sync.Mutex
	var transitions []bool
	sup := NewSupervisor(SupervisorConfig{
		BinaryPath:     fakeBin,
		ConfigDir:      dir,
		ConfigFile:     filepath.Join(dir, "config.yaml"),
		InternalCtl:    ctl.URL,
		DisableAutoRun: true,
	})
	unsub := sup.AddStateListener(func(running bool) {
		mu.Lock()
		transitions = append(transitions, running)
		mu.Unlock()
	})
	defer unsub()

	if err := sup.Start(context.Background()); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Exercise GC + scheduler churn to ensure locked OS thread keeps Pdeathsig from firing prematurely on Linux.
	for i := 0; i < 6; i++ {
		runtime.GC()
		runtime.Gosched()
		time.Sleep(40 * time.Millisecond)
		if !sup.IsRunning() {
			t.Fatalf("child exited prematurely during run iteration %d: %+v", i, sup.Status())
		}
	}

	// QuickStatus must report running/PID without cloning RecentStderr.
	qs := sup.QuickStatus()
	if !qs.Running || qs.PID <= 0 || len(qs.RecentStderr) != 0 {
		t.Fatalf("unexpected QuickStatus: %+v", qs)
	}
	// Wait briefly for child shell to flush stderr under heavy parallel test load.
	deadline := time.Now().Add(2 * time.Second)
	for len(sup.Status().RecentStderr) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if full := sup.Status(); len(full.RecentStderr) == 0 {
		t.Fatalf("expected stderr ring to still capture child output when stdio tee is disabled")
	}

	if err := sup.Stop(); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if sup.IsRunning() {
		t.Fatal("expected IsRunning=false after Stop")
	}

	mu.Lock()
	got := append([]bool(nil), transitions...)
	mu.Unlock()
	if len(got) != 2 || !got[0] || got[1] {
		t.Fatalf("expected state transitions [true, false], got %v", got)
	}

	// Verify GLASH_LOG_MIHOMO_STDIO env overrides work cleanly.
	t.Setenv("GLASH_MANAGED_BY", "merlin-pkg")
	t.Setenv("GLASH_LOG_MIHOMO_STDIO", "")
	if shouldTeeMihomoStdio() {
		t.Fatal("expected merlin-pkg to disable Mihomo stdio teeing by default")
	}
	t.Setenv("GLASH_LOG_MIHOMO_STDIO", "1")
	if !shouldTeeMihomoStdio() {
		t.Fatal("expected GLASH_LOG_MIHOMO_STDIO=1 to enable stdio teeing")
	}
}
