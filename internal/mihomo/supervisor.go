package mihomo

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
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
	StartedAt         time.Time `json:"startedAt,omitzero"`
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
	BaseContext    context.Context // Optional parent context cancelled on Service.Shutdown()
	OnEvent        func(level, message string)
	OnStarted      func(ctx context.Context, reason string)
	OnCrash        func(reason string, paused bool, recentStderr []string)
	OnStateChange  func(running bool)
}

type stateListenerEntry struct {
	id uint64
	fn func(running bool)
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

	manualStopped        bool
	restartCount         int
	autoRestartPaused    bool
	crashTimes           []time.Time
	autoCancel           context.CancelFunc
	stderr               *stderrRing
	nextListenerID       uint64
	stateListeners       []stateListenerEntry
	lastNotifiedRunning  bool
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

// AddStateListener registers a lightweight callback invoked whenever Mihomo transitions
// between running (controller ready) and stopped. Returns an idempotent unregister func.
func (s *Supervisor) AddStateListener(fn func(running bool)) func() {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	s.nextListenerID++
	id := s.nextListenerID
	s.stateListeners = append(s.stateListeners, stateListenerEntry{id: id, fn: fn})
	s.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			for i, entry := range s.stateListeners {
				if entry.id == id {
					copy(s.stateListeners[i:], s.stateListeners[i+1:])
					s.stateListeners[len(s.stateListeners)-1] = stateListenerEntry{}
					s.stateListeners = s.stateListeners[:len(s.stateListeners)-1]
					break
				}
			}
			s.mu.Unlock()
		})
	}
}

func (s *Supervisor) collectStateCallbacksLocked(running bool) []func(bool) {
	if s.lastNotifiedRunning == running {
		return nil
	}
	s.lastNotifiedRunning = running
	total := len(s.stateListeners)
	if s.cfg.OnStateChange != nil {
		total++
	}
	if total == 0 {
		return nil
	}
	out := make([]func(bool), 0, total)
	if s.cfg.OnStateChange != nil {
		out = append(out, s.cfg.OnStateChange)
	}
	for _, entry := range s.stateListeners {
		out = append(out, entry.fn)
	}
	return out
}

func dispatchStateCallbacks(cbs []func(bool), running bool) {
	for _, fn := range cbs {
		fn(running)
	}
}

func (s *Supervisor) baseCtx() context.Context {
	if s.cfg.BaseContext != nil {
		return s.cfg.BaseContext
	}
	return context.Background()
}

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

// IsRunning reports whether Mihomo is currently running without allocating a RecentStderr copy.
func (s *Supervisor) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// QuickStatus returns current runtime metadata without cloning the RecentStderr ring buffer.
func (s *Supervisor) QuickStatus() Status {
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

// shouldTeeMihomoStdio controls whether Mihomo's stdout/stderr are copied to glashd's
// stdout/stderr in addition to the bounded in-memory s.stderr ring buffer.
// Redirected log files (e.g. Merlin /tmp/glashd.log tmpfs) and managed router/mobile packages
// stay silent unless GLASH_LOG_MIHOMO_STDIO=1 is explicitly set.
func shouldTeeMihomoStdio() bool {
	if raw := strings.TrimSpace(os.Getenv("GLASH_LOG_MIHOMO_STDIO")); raw != "" {
		switch strings.ToLower(raw) {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GLASH_MANAGED_BY"))) {
	case "merlin-pkg", "openwrt-pkg", "android-apk":
		return false
	}
	info, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	if info.Mode().IsRegular() {
		return false
	}
	if (info.Mode() & os.ModeCharDevice) != 0 {
		return true
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	if _, err := os.Stat("/run/.containerenv"); err == nil {
		return true
	}
	return false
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
