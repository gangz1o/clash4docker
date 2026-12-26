package memguard

import (
	"bufio"
	"context"
	"fmt"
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

	defaultGlashUncappedLimit = 32 * MiB
	defaultGlashUncappedGOGC  = 50
	defaultMihomoUncappedGOGC = 80
	defaultHelperGOGC         = 20
	defaultHelperMaxLimit     = 96 * MiB
	tightMemoryThreshold      = 256 * MiB
	minGlashLimit             = 10 * MiB
	minMihomoLimit            = 24 * MiB
	minHelperLimit            = 20 * MiB
	releaseMinInterval        = 3 * time.Second
	pressureCooldown          = 10 * time.Second
	pressureThresholdPct      = 80
)

// DetectedLimit describes the memory ceiling observed from cgroup or host /proc/meminfo.
type DetectedLimit struct {
	Bytes           int64  `json:"bytes"`
	Source          string `json:"source"` // cgroup-v2 | cgroup-v1 | meminfo | none
	ContainerCapped bool   `json:"containerCapped"`
}

// Budget holds coordinated memory limits, GC targets, and GOMAXPROCS ceilings for
// glashd, mihomo, and short-lived helper subprocesses.
type Budget struct {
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

// MemoryPressureSample captures an instantaneous cgroup working-set / Go heap reading.
type MemoryPressureSample struct {
	WorkingSetBytes int64
	LimitBytes      int64
	UsedPercent     int
	HighPressure    bool
	Source          string
}

var (
	activeMu          sync.RWMutex
	activeBudget      Budget
	activeInitialized bool

	lastReleaseUnixNano  atomic.Int64
	lastPressureUnixNano atomic.Int64

	// Global semaphore serializing all short-lived mihomo helper subprocesses
	// (`mihomo -t`, `mihomo convert-ruleset`) so at most ONE helper runs at any instant.
	helperSem = make(chan struct{}, 1)

	hooksMu       sync.RWMutex
	pressureHooks []func()

	watchdogMu     sync.Mutex
	watchdogCancel context.CancelFunc
)

// Init detects container/host memory constraints, computes coordinated budgets for glashd & mihomo,
// and applies glashd's own GOMAXPROCS, GOMEMLIMIT, and GOGC immediately.
func Init() Budget {
	detected := DetectMemoryLimit()
	b := ComputeBudget(detected, os.Getenv)

	activeMu.Lock()
	activeBudget = b
	activeInitialized = true
	activeMu.Unlock()

	if b.GlashMaxProcs > 0 && strings.TrimSpace(os.Getenv("GOMAXPROCS")) == "" {
		if cur := runtime.GOMAXPROCS(0); cur > b.GlashMaxProcs {
			runtime.GOMAXPROCS(b.GlashMaxProcs)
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
// (<= 256MiB container/host pool or explicit GLASH_LOW_MEMORY=true).
func IsTightMemory() bool {
	return CurrentBudget().TightMemory
}

// RegisterPressureHook registers a lightweight callback invoked when cgroup working-set
// or glashd heap pressure approaches its ceiling (e.g. to flush optional caches or idle conns).
func RegisterPressureHook(fn func()) {
	if fn == nil {
		return
	}
	hooksMu.Lock()
	pressureHooks = append(pressureHooks, fn)
	hooksMu.Unlock()
}

// TriggerPressureRelief runs all registered pressure hooks and returns freed heap pages to the OS.
// Calls are rate-limited unless force is true.
func TriggerPressureRelief(force bool) {
	now := time.Now().UnixNano()
	if !force {
		prev := lastPressureUnixNano.Load()
		if prev > 0 && time.Duration(now-prev) < pressureCooldown {
			return
		}
		if !lastPressureUnixNano.CompareAndSwap(prev, now) {
			return
		}
	} else {
		lastPressureUnixNano.Store(now)
	}

	hooksMu.RLock()
	hooks := append([]func(){}, pressureHooks...)
	hooksMu.RUnlock()

	for _, fn := range hooks {
		fn()
	}
	ReleaseOSMemory()
}

// StartWatchdog launches a single background goroutine that periodically checks container cgroup
// working-set memory and glashd heap pressure, shedding caches before Linux OOM-Killer triggers.
func StartWatchdog(ctx context.Context) {
	watchdogMu.Lock()
	if watchdogCancel != nil {
		watchdogMu.Unlock()
		return
	}
	wCtx, cancel := context.WithCancel(ctx)
	watchdogCancel = cancel
	watchdogMu.Unlock()

	b := CurrentBudget()
	interval := 30 * time.Second
	if b.Detected.ContainerCapped || b.TightMemory {
		interval = 15 * time.Second
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-wCtx.Done():
				return
			case <-ticker.C:
				if sample := SampleMemoryPressure(CurrentBudget()); sample.HighPressure {
					TriggerPressureRelief(false)
				}
			}
		}
	}()
}

// StopWatchdog terminates the background memory pressure watchdog if running.
func StopWatchdog() {
	watchdogMu.Lock()
	cancel := watchdogCancel
	watchdogCancel = nil
	watchdogMu.Unlock()
	if cancel != nil {
		cancel()
	}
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

// SampleMemoryPressure reads current cgroup working-set memory (subtracting reclaimable inactive_file)
// and falls back to glashd Go HeapInuse vs GlashLimitBytes.
func SampleMemoryPressure(b Budget) MemoryPressureSample {
	if runtime.GOOS == "linux" && b.Detected.ContainerCapped && b.Detected.Bytes > 0 {
		if ws, src, ok := readCgroupWorkingSetFrom(
			"/sys/fs/cgroup/memory.current",
			"/sys/fs/cgroup/memory.stat",
			"/sys/fs/cgroup/memory/memory.usage_in_bytes",
			"/sys/fs/cgroup/memory/memory.stat",
		); ok {
			pct := int(ws * 100 / b.Detected.Bytes)
			return MemoryPressureSample{
				WorkingSetBytes: ws,
				LimitBytes:      b.Detected.Bytes,
				UsedPercent:     pct,
				HighPressure:    pct >= pressureThresholdPct,
				Source:          src,
			}
		}
	}

	if b.GlashLimitBytes > 0 {
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		inuse := int64(ms.HeapInuse)
		pct := int(inuse * 100 / b.GlashLimitBytes)
		return MemoryPressureSample{
			WorkingSetBytes: inuse,
			LimitBytes:      b.GlashLimitBytes,
			UsedPercent:     pct,
			HighPressure:    pct >= 85,
			Source:          "go-heap",
		}
	}
	return MemoryPressureSample{Source: "none"}
}

func readCgroupWorkingSetFrom(v2Cur, v2Stat, v1Usage, v1Stat string) (int64, string, bool) {
	if cur := readCgroupLimitFile(v2Cur); cur > 0 {
		inactiveFile := readCgroupStatField(v2Stat, "inactive_file")
		ws := cur - inactiveFile
		if ws < 0 {
			ws = 0
		}
		return ws, "cgroup-v2", true
	}
	if cur := readCgroupLimitFile(v1Usage); cur > 0 {
		inactiveFile := readCgroupStatField(v1Stat, "total_inactive_file")
		if inactiveFile == 0 {
			inactiveFile = readCgroupStatField(v1Stat, "inactive_file")
		}
		ws := cur - inactiveFile
		if ws < 0 {
			ws = 0
		}
		return ws, "cgroup-v1", true
	}
	return 0, "", false
}

func readCgroupStatField(path, field string) int64 {
	if path == "" || field == "" {
		return 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()

	prefix := field + " "
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		val, err := strconv.ParseInt(strings.TrimSpace(line[len(prefix):]), 10, 64)
		if err != nil || val < 0 {
			return 0
		}
		return val
	}
	return 0
}

// DetectMemoryLimit inspects Linux cgroup v2, cgroup v1, and /proc/meminfo.
func DetectMemoryLimit() DetectedLimit {
	if runtime.GOOS != "linux" {
		return DetectedLimit{Source: "none"}
	}
	return detectMemoryLimitFrom(
		"/sys/fs/cgroup/memory.max",
		"/sys/fs/cgroup/memory.high",
		"/sys/fs/cgroup/memory/memory.limit_in_bytes",
		"/proc/meminfo",
	)
}

func detectMemoryLimitFrom(cgroupV2Max, cgroupV2High, cgroupV1Limit, meminfoPath string) DetectedLimit {
	memTotal := readMemInfoTotal(meminfoPath)

	// 1. cgroup v2: memory.max (and memory.high if stricter).
	v2Max := readCgroupLimitFile(cgroupV2Max)
	v2High := readCgroupLimitFile(cgroupV2High)
	v2 := v2Max
	if v2High > 0 && (v2 == 0 || v2High < v2) {
		v2 = v2High
	}
	if v2 > 0 {
		// If cgroup limit exceeds physical RAM, cap at physical RAM while still treating as capped.
		if memTotal > 0 && v2 > memTotal {
			v2 = memTotal
		}
		return DetectedLimit{
			Bytes:           v2,
			Source:          "cgroup-v2",
			ContainerCapped: true,
		}
	}

	// 2. cgroup v1: memory.limit_in_bytes.
	if v1 := readCgroupLimitFile(cgroupV1Limit); v1 > 0 {
		// Some kernels report host RAM as cgroup v1 limit when uncapped; treat <= 95% of host RAM as capped.
		capped := memTotal == 0 || v1 < (memTotal*95/100)
		if memTotal > 0 && v1 > memTotal {
			v1 = memTotal
		}
		if capped {
			return DetectedLimit{
				Bytes:           v1,
				Source:          "cgroup-v1",
				ContainerCapped: true,
			}
		}
	}

	// 3. Fallback to host physical memory (/proc/meminfo).
	if memTotal > 0 {
		return DetectedLimit{
			Bytes:           memTotal,
			Source:          "meminfo",
			ContainerCapped: false,
		}
	}
	return DetectedLimit{Source: "none"}
}

func readCgroupLimitFile(path string) int64 {
	if path == "" {
		return 0
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	s := strings.TrimSpace(string(raw))
	if s == "" || strings.EqualFold(s, "max") {
		return 0
	}
	val, err := strconv.ParseInt(s, 10, 64)
	if err != nil || val <= 0 || val >= unlimitedSentinel {
		return 0
	}
	return val
}

func readMemInfoTotal(path string) int64 {
	if path == "" {
		return 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || kb <= 0 {
			return 0
		}
		return kb * KiB
	}
	return 0
}

// ComputeBudget computes coordinated memory ceilings, GOGC, and GOMAXPROCS values
// from detected limits and environment overrides.
func ComputeBudget(detected DetectedLimit, lookupEnv func(string) string) Budget {
	if lookupEnv == nil {
		lookupEnv = func(string) string { return "" }
	}
	lowMem := parseBoolEnv(lookupEnv("GLASH_LOW_MEMORY"))
	b := Budget{
		Detected:       detected,
		LowMemoryMode:  lowMem,
		HelperMaxProcs: 1,
	}

	// Determine effective total memory pool when operating in constrained/container/low-memory mode.
	constrained := detected.ContainerCapped || lowMem || (detected.Bytes > 0 && detected.Bytes <= 512*MiB)
	if constrained {
		pool := detected.Bytes
		if lowMem && (pool == 0 || pool > 256*MiB) {
			pool = 256 * MiB
		}
		if pool <= 0 {
			pool = 256 * MiB
		}
		b.TightMemory = lowMem || pool <= tightMemoryThreshold

		// Reserve OS / mmap (geoip.metadb, country.mmdb, bbolt cache.db) / socket-buffer / stack
		// headroom (~20%, clamped 16MiB..96MiB) because Go GOMEMLIMIT only governs Go heap/runtime.
		headroom := pool * 20 / 100
		if headroom < 16*MiB {
			headroom = 16 * MiB
		}
		if headroom > 96*MiB {
			headroom = 96 * MiB
		}

		// Pair tight glashd budgets with Go GOMEMLIMIT-guided Mihomo GOGC (higher GOGC lets Mihomo
		// avoid thrashing GC when below ceiling while GOMEMLIMIT smoothly paces GC near the cap).
		switch {
		case pool <= 96*MiB:
			b.GlashLimitBytes = 10 * MiB
			b.GlashGOGC = 25
			b.GlashMaxProcs = 1
			b.MihomoGOGC = 40
			b.MihomoMaxProcs = 2
		case pool <= 192*MiB:
			b.GlashLimitBytes = 12 * MiB
			b.GlashGOGC = 30
			b.GlashMaxProcs = 1
			b.MihomoGOGC = 50
			b.MihomoMaxProcs = 2
		case pool <= 384*MiB:
			b.GlashLimitBytes = 16 * MiB
			b.GlashGOGC = 35
			b.GlashMaxProcs = 2
			b.MihomoGOGC = 60
		case pool <= 768*MiB:
			b.GlashLimitBytes = 24 * MiB
			b.GlashGOGC = 45
			b.GlashMaxProcs = 2
			b.MihomoGOGC = 75
		default:
			b.GlashLimitBytes = 32 * MiB
			b.GlashGOGC = 50
			b.GlashMaxProcs = 2
			b.MihomoGOGC = defaultMihomoUncappedGOGC
		}

		if lowMem && b.GlashMaxProcs > 1 {
			b.GlashMaxProcs = 1
		}

		mihomoBudget := pool - headroom - b.GlashLimitBytes
		if mihomoBudget < minMihomoLimit {
			mihomoBudget = maxInt64(minMihomoLimit, pool*55/100)
		}
		b.MihomoLimitBytes = mihomoBudget

		helperShare := mihomoBudget * 40 / 100
		if b.TightMemory {
			helperShare = minInt64(32*MiB, mihomoBudget*35/100)
		}
		b.HelperLimitBytes = clampInt64(helperShare, minHelperLimit, defaultHelperMaxLimit)
		b.HelperGOGC = defaultHelperGOGC
	} else {
		// Uncapped host: keep glashd razor-thin (<=2 Ps, 32MiB ceiling) and give Mihomo
		// high throughput GOGC=80 with a clean GOMEMLIMIT safety cap.
		b.GlashLimitBytes = defaultGlashUncappedLimit
		b.GlashGOGC = defaultGlashUncappedGOGC
		b.GlashMaxProcs = 2
		b.MihomoGOGC = defaultMihomoUncappedGOGC
		b.HelperGOGC = defaultHelperGOGC
		if detected.Bytes > 0 {
			capMihomo := detected.Bytes * 40 / 100
			if capMihomo > 512*MiB {
				capMihomo = 512 * MiB
			}
			if capMihomo < 128*MiB {
				capMihomo = 128 * MiB
			}
			b.MihomoLimitBytes = capMihomo
			b.HelperLimitBytes = clampInt64(capMihomo/3, minHelperLimit, defaultHelperMaxLimit)
		} else {
			b.HelperLimitBytes = defaultHelperMaxLimit
		}
	}

	// Honor explicit environment overrides in clear priority order:
	// Specific override (GLASH_* / MIHOMO_*) > standard Go env (GOMEMLIMIT / GOGC) > auto budget.
	if v, ok := ParseBytes(lookupEnv("GOMEMLIMIT")); ok {
		b.MihomoLimitBytes = v
		b.GlashLimitBytes = clampInt64(v/6, minGlashLimit, defaultGlashUncappedLimit)
		b.HelperLimitBytes = clampInt64(v/3, minHelperLimit, defaultHelperMaxLimit)
	}
	if v, ok := ParseBytes(lookupEnv("GLASH_MEM_LIMIT")); ok {
		b.GlashLimitBytes = v
	}
	if v, ok := ParseBytes(lookupEnv("MIHOMO_MEM_LIMIT")); ok {
		b.MihomoLimitBytes = v
		b.HelperLimitBytes = clampInt64(v/3, minHelperLimit, defaultHelperMaxLimit)
	}

	if v, ok := parseGOGC(lookupEnv("GOGC")); ok {
		b.GlashGOGC = v
		b.MihomoGOGC = v
	}
	if v, ok := parseGOGC(lookupEnv("GLASH_GOGC")); ok {
		b.GlashGOGC = v
	}
	if v, ok := parseGOGC(lookupEnv("MIHOMO_GOGC")); ok {
		b.MihomoGOGC = v
	}

	return b
}

// Summary formats a concise human-readable startup log line.
func (b Budget) Summary() string {
	src := b.Detected.Source
	if b.Detected.Bytes > 0 {
		src = fmt.Sprintf("%s=%s", b.Detected.Source, FormatGoMemLimit(b.Detected.Bytes))
	}
	mihomoStr := "auto"
	if b.MihomoLimitBytes > 0 {
		mihomoStr = FormatGoMemLimit(b.MihomoLimitBytes)
	}
	return fmt.Sprintf("memguard(%s, lowMem=%v, tight=%v): glashd=%s(GOGC=%d,P<=%d) mihomo=%s(GOGC=%d) helper=%s(GOGC=%d,P=%d)",
		src, b.LowMemoryMode, b.TightMemory,
		FormatGoMemLimit(b.GlashLimitBytes), b.GlashGOGC, b.GlashMaxProcs,
		mihomoStr, b.MihomoGOGC,
		FormatGoMemLimit(b.HelperLimitBytes), b.HelperGOGC, b.HelperMaxProcs,
	)
}

// ParseBytes parses Go-style memory strings such as "64MiB", "128M", "1GiB", "256MB", or raw bytes.
func ParseBytes(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	upper := strings.ToUpper(s)
	mult := int64(1)
	numPart := upper

	suffixes := []struct {
		sfx  string
		mult int64
	}{
		{"GIB", GiB}, {"GB", GiB}, {"GI", GiB}, {"G", GiB},
		{"MIB", MiB}, {"MB", MiB}, {"MI", MiB}, {"M", MiB},
		{"KIB", KiB}, {"KB", KiB}, {"KI", KiB}, {"K", KiB},
		{"B", 1},
	}
	for _, item := range suffixes {
		if strings.HasSuffix(upper, item.sfx) {
			numPart = strings.TrimSpace(strings.TrimSuffix(upper, item.sfx))
			mult = item.mult
			break
		}
	}
	val, err := strconv.ParseInt(numPart, 10, 64)
	if err != nil || val <= 0 {
		return 0, false
	}
	return val * mult, true
}

// FormatGoMemLimit formats a byte count into a valid Go GOMEMLIMIT string (e.g. "64MiB").
func FormatGoMemLimit(bytes int64) string {
	if bytes <= 0 {
		return "0B"
	}
	if bytes%MiB == 0 {
		return strconv.FormatInt(bytes/MiB, 10) + "MiB"
	}
	if bytes >= MiB {
		return strconv.FormatInt((bytes+MiB/2)/MiB, 10) + "MiB"
	}
	if bytes%KiB == 0 {
		return strconv.FormatInt(bytes/KiB, 10) + "KiB"
	}
	return strconv.FormatInt(bytes, 10) + "B"
}

func parseGOGC(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 5 || v > 1000 {
		return 0, false
	}
	return v, true
}

func parseBoolEnv(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func clampInt64(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
