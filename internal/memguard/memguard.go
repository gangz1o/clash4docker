package memguard

import (
	"context"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	KiB = int64(1024)
	MiB = 1024 * KiB
	GiB = 1024 * MiB

	// Values >= 1 PiB in cgroup v1 memory.limit_in_bytes mean "unlimited".
	unlimitedSentinel = int64(1) << 50

	defaultGlashUncappedLimit  = 32 * MiB
	defaultGlashUncappedGOGC   = 50
	defaultMihomoUncappedGOGC  = 80
	defaultMihomoFallbackLimit = 256 * MiB
	defaultDesktopGlashLimit   = 96 * MiB
	defaultDesktopGlashGOGC    = 50
	defaultDesktopMihomoLow    = 192 * MiB
	defaultDesktopMihomoHigh   = 256 * MiB
	defaultDesktopMihomoGOGC   = 60
	defaultDesktopHelperLimit  = 64 * MiB
	defaultMobileGlashLimit    = 16 * MiB
	defaultMobileGlashGOGC     = 30
	defaultMobileGlashMaxProcs = 2
	defaultMobileMihomoLimit   = 64 * MiB
	defaultMobileMihomoGOGC    = 40
	defaultMobileHelperLimit   = 32 * MiB
	defaultHelperGOGC          = 20
	defaultHelperMaxLimit      = 96 * MiB
	tightMemoryThreshold       = 256 * MiB
	minGlashLimit              = 10 * MiB
	minMihomoLimit             = 24 * MiB
	minHelperLimit             = 20 * MiB
	releaseMinInterval         = 3 * time.Second
	pressureCooldown           = 10 * time.Second
	pressureThresholdPct       = 80
)

// DetectedLimit describes the memory ceiling observed from cgroup, /proc/meminfo, sysctl, or WinAPI.
type DetectedLimit struct {
	Bytes           int64  `json:"bytes"`
	Source          string `json:"source"` // cgroup-v2 | cgroup-v1 | meminfo | sysctl | winapi | none
	ContainerCapped bool   `json:"containerCapped"`
}

// Budget holds coordinated memory limits, GC targets, and GOMAXPROCS ceilings for
// glashd, mihomo, and short-lived helper subprocesses.
type Budget struct {
	Profile          string // mobile | desktop | constrained | default
	Detected         DetectedLimit
	LowMemoryMode    bool
	TightMemory      bool
	GlashLimitBytes  int64
	GlashGOGC        int
	GlashMaxProcs    int // 0 = leave runtime default (or explicit env)
	MihomoLimitBytes int64
	MihomoGOGC       int
	MihomoMaxProcs   int // 0 = inherit host CPUs for full throughput
	HelperLimitBytes int64
	HelperGOGC       int
	HelperMaxProcs   int // always 1 by default to avoid parallel per-P spikes
}

var (
	activeMu          sync.RWMutex
	activeBudget      Budget
	activeInitialized bool

	lastReleaseUnixNano atomic.Int64

	// Global semaphore serializing all short-lived mihomo helper subprocesses
	// (`mihomo -t`, `mihomo convert-ruleset`) so at most ONE helper runs at any instant.
	helperSem = make(chan struct{}, 1)
)

// Init detects container/host memory constraints, computes coordinated budgets for glashd & mihomo,
// and applies glashd's own GOMAXPROCS, GOMEMLIMIT, and GOGC immediately.
func Init() Budget {
	return initWithLookup(os.Getenv)
}

// InitDesktop initializes memguard using the desktop GUI profile (96MiB glashd ceiling,
// min(4, numCPU) procs, and a real 192MiB-256MiB Mihomo GOMEMLIMIT) while still honoring
// explicit GLASH_* / MIHOMO_* environment overrides.
func InitDesktop() Budget {
	return initWithLookup(func(k string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		if k == "GLASH_PROFILE" {
			return "desktop"
		}
		return ""
	})
}

func initWithLookup(lookupEnv func(string) string) Budget {
	detected := DetectMemoryLimit()
	b := computeBudgetForOS(runtime.GOOS, runtime.NumCPU(), detected, lookupEnv)

	activeMu.Lock()
	activeBudget = b
	activeInitialized = true
	activeMu.Unlock()

	if b.GlashMaxProcs > 0 {
		if _, explicitGlash := parseMaxProcs(lookupEnv("GLASH_MAXPROCS")); explicitGlash {
			runtime.GOMAXPROCS(b.GlashMaxProcs)
		} else if strings.TrimSpace(lookupEnv("GOMAXPROCS")) == "" {
			if cur := runtime.GOMAXPROCS(0); cur > b.GlashMaxProcs {
				runtime.GOMAXPROCS(b.GlashMaxProcs)
			}
		}
	}
	if b.GlashGOGC > 0 {
		debug.SetGCPercent(b.GlashGOGC)
	}
	if b.GlashLimitBytes > 0 {
		debug.SetMemoryLimit(b.GlashLimitBytes)
	}
	return b
}

// CurrentBudget returns the active memory budget, computing it lazily if Init was not called yet.
func CurrentBudget() Budget {
	activeMu.RLock()
	if activeInitialized {
		b := activeBudget
		activeMu.RUnlock()
		return b
	}
	activeMu.RUnlock()

	b := ComputeBudget(DetectMemoryLimit(), os.Getenv)
	activeMu.Lock()
	if !activeInitialized {
		activeBudget = b
		activeInitialized = true
	} else {
		b = activeBudget
	}
	activeMu.Unlock()
	return b
}

// IsTightMemory reports whether glash is running under tight RAM constraints
// (<= 256MiB container/host pool, Android/mobile profile, or explicit GLASH_LOW_MEMORY=true).
func IsTightMemory() bool {
	return CurrentBudget().TightMemory
}

// IsLowMemory reports whether glash is running in low-memory mode (explicit GLASH_LOW_MEMORY
// or Android/mobile profile).
func IsLowMemory() bool {
	return CurrentBudget().LowMemoryMode
}

// IsMobile reports whether glash is running under the Android/mobile profile.
func IsMobile() bool {
	if runtime.GOOS == "android" || parseBoolEnv(os.Getenv("GLASH_MOBILE")) || isMobileProfile(os.Getenv("GLASH_PROFILE")) {
		return true
	}
	return CurrentBudget().Profile == "mobile"
}

// IsDesktop reports whether glash is running under a desktop OS or explicit desktop profile.
func IsDesktop() bool {
	if IsMobile() {
		return false
	}
	if raw := strings.TrimSpace(os.Getenv("GLASH_PROFILE")); raw != "" {
		return isDesktopProfile(raw)
	}
	if CurrentBudget().Profile == "desktop" {
		return true
	}
	return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
}

// AcquireHelperSlot serializes short-lived mihomo helper subprocesses (`mihomo -t`, `convert-ruleset`)
// so concurrent requests never spawn multiple Mihomo processes simultaneously in a tight cgroup.
func AcquireHelperSlot(ctx context.Context) (func(), error) {
	select {
	case helperSem <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() { <-helperSem })
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// MihomoEnv returns an environment slice with Mihomo's coordinated GOMEMLIMIT, GOGC, and optional GOMAXPROCS.
func MihomoEnv(base []string) []string {
	b := CurrentBudget()
	return ApplySubprocessEnvWithProcs(base, b.MihomoLimitBytes, b.MihomoGOGC, b.MihomoMaxProcs, false)
}

// HelperEnv returns an environment slice with tight GOMEMLIMIT, GOGC, and GOMAXPROCS=1
// for short-lived mihomo validation (`-t`) or ruleset conversion (`convert-ruleset`) subprocesses.
func HelperEnv(base []string) []string {
	b := CurrentBudget()
	return ApplySubprocessEnvWithProcs(base, b.HelperLimitBytes, b.HelperGOGC, b.HelperMaxProcs, true)
}

// ApplySubprocessEnv returns a copy of base with GOMEMLIMIT and GOGC cleanly replaced/appended.
func ApplySubprocessEnv(base []string, memLimitBytes int64, gogc int) []string {
	return ApplySubprocessEnvWithProcs(base, memLimitBytes, gogc, 0, false)
}

// ApplySubprocessEnvWithProcs returns a copy of base with GOMEMLIMIT, GOGC, and optional GOMAXPROCS applied.
// When forceMaxProcs is false, an existing GOMAXPROCS in base is preserved.
func ApplySubprocessEnvWithProcs(base []string, memLimitBytes int64, gogc, maxProcs int, forceMaxProcs bool) []string {
	hasExplicitProcs := false
	if !forceMaxProcs {
		for _, kv := range base {
			if strings.HasPrefix(kv, "GOMAXPROCS=") && len(kv) > len("GOMAXPROCS=") {
				hasExplicitProcs = true
				break
			}
		}
	}
	applyProcs := maxProcs > 0 && (forceMaxProcs || !hasExplicitProcs)

	out := make([]string, 0, len(base)+3)
	for _, kv := range base {
		if memLimitBytes > 0 && strings.HasPrefix(kv, "GOMEMLIMIT=") {
			continue
		}
		if gogc > 0 && strings.HasPrefix(kv, "GOGC=") {
			continue
		}
		if applyProcs && strings.HasPrefix(kv, "GOMAXPROCS=") {
			continue
		}
		out = append(out, kv)
	}
	if memLimitBytes > 0 {
		out = append(out, "GOMEMLIMIT="+FormatGoMemLimit(memLimitBytes))
	}
	if gogc > 0 {
		out = append(out, "GOGC="+strconv.Itoa(gogc))
	}
	if applyProcs {
		out = append(out, "GOMAXPROCS="+strconv.Itoa(maxProcs))
	}
	return out
}

// ReleaseOSMemory returns unused heap pages to the OS after heavy transient allocations
// (e.g., YAML compilation, subscription refresh, ruleset search, core upgrade).
// Calls are rate-limited to avoid back-to-back STW pauses.
func ReleaseOSMemory() {
	now := time.Now().UnixNano()
	prev := lastReleaseUnixNano.Load()
	if prev > 0 && time.Duration(now-prev) < releaseMinInterval {
		return
	}
	if !lastReleaseUnixNano.CompareAndSwap(prev, now) {
		return
	}
	debug.FreeOSMemory()
}

// DetectMemoryLimit inspects platform memory ceilings: Linux/Android cgroup v2/v1 & /proc/meminfo,
// macOS hw.memsize sysctl, or Windows GlobalMemoryStatusEx.
func DetectMemoryLimit() DetectedLimit {
	return detectPlatformMemoryLimit()
}
