package memguard

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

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
	return computeBudgetForOS(runtime.GOOS, runtime.NumCPU(), detected, lookupEnv)
}

func computeBudgetForOS(goos string, numCPU int, detected DetectedLimit, lookupEnv func(string) string) Budget {
	if lookupEnv == nil {
		lookupEnv = func(string) string { return "" }
	}
	lowMem := parseBoolEnv(lookupEnv("GLASH_LOW_MEMORY"))
	rawProfile := strings.TrimSpace(lookupEnv("GLASH_PROFILE"))
	isMobile := goos == "android" || parseBoolEnv(lookupEnv("GLASH_MOBILE")) || isMobileProfile(rawProfile)
	isDesktop := !isMobile && isDesktopProfile(rawProfile)
	constrained := detected.ContainerCapped || lowMem || (detected.Bytes > 0 && detected.Bytes <= 512*MiB)

	var b Budget
	switch {
	case isMobile:
		b = computeMobileBudget(detected)
	case isDesktop && !constrained:
		b = computeDesktopBudget(numCPU, detected, true)
	case constrained:
		b = computeConstrainedBudget(detected, lowMem)
	case goos == "darwin" || goos == "windows":
		b = computeDesktopBudget(numCPU, detected, false)
	default:
		b = computeDefaultHostBudget(detected)
	}

	applyBudgetEnvOverrides(&b, lookupEnv)
	return b
}

func computeMobileBudget(detected DetectedLimit) Budget {
	return Budget{
		Profile:          "mobile",
		Detected:         detected,
		LowMemoryMode:    true,
		TightMemory:      true,
		GlashLimitBytes:  defaultMobileGlashLimit,
		GlashGOGC:        defaultMobileGlashGOGC,
		GlashMaxProcs:    defaultMobileGlashMaxProcs,
		MihomoLimitBytes: defaultMobileMihomoLimit,
		MihomoGOGC:       defaultMobileMihomoGOGC,
		MihomoMaxProcs:   2,
		HelperLimitBytes: defaultMobileHelperLimit,
		HelperGOGC:       defaultHelperGOGC,
		HelperMaxProcs:   1,
	}
}

func computeDesktopBudget(numCPU int, detected DetectedLimit, explicitDesktop bool) Budget {
	procs := desktopMaxProcs(numCPU)
	glashLimit := defaultGlashUncappedLimit
	glashGOGC := defaultGlashUncappedGOGC
	glashProcs := 2
	if explicitDesktop {
		glashLimit = defaultDesktopGlashLimit
		glashGOGC = defaultDesktopGlashGOGC
		glashProcs = procs
	}
	return Budget{
		Profile:          "desktop",
		Detected:         detected,
		GlashLimitBytes:  glashLimit,
		GlashGOGC:        glashGOGC,
		GlashMaxProcs:    glashProcs,
		MihomoLimitBytes: desktopMihomoLimit(detected.Bytes),
		MihomoGOGC:       defaultDesktopMihomoGOGC,
		MihomoMaxProcs:   procs,
		HelperLimitBytes: defaultDesktopHelperLimit,
		HelperGOGC:       defaultHelperGOGC,
		HelperMaxProcs:   1,
	}
}

func computeConstrainedBudget(detected DetectedLimit, lowMem bool) Budget {
	b := Budget{
		Profile:        "constrained",
		Detected:       detected,
		LowMemoryMode:  lowMem,
		HelperMaxProcs: 1,
		HelperGOGC:     defaultHelperGOGC,
	}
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
	headroom := clampInt64(pool*20/100, 16*MiB, 96*MiB)

	switch {
	case pool <= 96*MiB:
		b.GlashLimitBytes, b.GlashGOGC, b.GlashMaxProcs = 10*MiB, 25, 1
		b.MihomoGOGC, b.MihomoMaxProcs = 40, 2
	case pool <= 192*MiB:
		b.GlashLimitBytes, b.GlashGOGC, b.GlashMaxProcs = 12*MiB, 30, 1
		b.MihomoGOGC, b.MihomoMaxProcs = 50, 2
	case pool <= 384*MiB:
		b.GlashLimitBytes, b.GlashGOGC, b.GlashMaxProcs = 16*MiB, 35, 2
		b.MihomoGOGC = 60
	case pool <= 768*MiB:
		b.GlashLimitBytes, b.GlashGOGC, b.GlashMaxProcs = 24*MiB, 45, 2
		b.MihomoGOGC = 75
	default:
		b.GlashLimitBytes, b.GlashGOGC, b.GlashMaxProcs = 32*MiB, 50, 2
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
	return b
}

func computeDefaultHostBudget(detected DetectedLimit) Budget {
	b := Budget{
		Profile:         "default",
		Detected:        detected,
		GlashLimitBytes: defaultGlashUncappedLimit,
		GlashGOGC:       defaultGlashUncappedGOGC,
		GlashMaxProcs:   2,
		MihomoGOGC:      defaultMihomoUncappedGOGC,
		HelperGOGC:      defaultHelperGOGC,
		HelperMaxProcs:  1,
	}
	if detected.Bytes > 0 {
		capMihomo := clampInt64(detected.Bytes*40/100, 128*MiB, 512*MiB)
		b.MihomoLimitBytes = capMihomo
		b.HelperLimitBytes = clampInt64(capMihomo/3, minHelperLimit, defaultHelperMaxLimit)
	} else {
		b.MihomoLimitBytes = defaultMihomoFallbackLimit
		b.HelperLimitBytes = defaultHelperMaxLimit
	}
	return b
}

func applyBudgetEnvOverrides(b *Budget, lookupEnv func(string) string) {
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
	if v, ok := parseMaxProcs(lookupEnv("GLASH_MAXPROCS")); ok {
		b.GlashMaxProcs = v
	}
	if v, ok := parseMaxProcs(lookupEnv("MIHOMO_MAXPROCS")); ok {
		b.MihomoMaxProcs = v
	}
}

func desktopMaxProcs(numCPU int) int {
	if numCPU <= 1 {
		return 1
	}
	if numCPU > 4 {
		return 4
	}
	return numCPU
}

func desktopMihomoLimit(hostBytes int64) int64 {
	if hostBytes > 0 && hostBytes <= 8*GiB {
		return defaultDesktopMihomoLow
	}
	return defaultDesktopMihomoHigh
}

func isMobileProfile(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "mobile", "android":
		return true
	default:
		return false
	}
}

func isDesktopProfile(raw string) bool {
	return strings.EqualFold(strings.TrimSpace(raw), "desktop")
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
	mihomoProcs := ""
	if b.MihomoMaxProcs > 0 {
		mihomoProcs = fmt.Sprintf(",P<=%d", b.MihomoMaxProcs)
	}
	return fmt.Sprintf("memguard(%s, profile=%s, lowMem=%v, tight=%v): glashd=%s(GOGC=%d,P<=%d) mihomo=%s(GOGC=%d%s) helper=%s(GOGC=%d,P=%d)",
		src, b.Profile, b.LowMemoryMode, b.TightMemory,
		FormatGoMemLimit(b.GlashLimitBytes), b.GlashGOGC, b.GlashMaxProcs,
		mihomoStr, b.MihomoGOGC, mihomoProcs,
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

func parseMaxProcs(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 1 || v > 256 {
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
