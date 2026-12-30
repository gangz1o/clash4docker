package memguard

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseBytesAndFormat(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"64MiB", 64 * MiB, true},
		{"128m", 128 * MiB, true},
		{"256MB", 256 * MiB, true},
		{"1GiB", 1 * GiB, true},
		{"512KiB", 512 * KiB, true},
		{"1048576", 1048576, true},
		{"", 0, false},
		{"0", 0, false},
		{"-10MiB", 0, false},
		{"abc", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseBytes(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("ParseBytes(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	if s := FormatGoMemLimit(64 * MiB); s != "64MiB" {
		t.Fatalf("FormatGoMemLimit(64MiB) = %q", s)
	}
}

func TestDetectMemoryLimitCgroupV2AndV1Fallback(t *testing.T) {
	dir := t.TempDir()
	v2Max := filepath.Join(dir, "memory.max")
	v2High := filepath.Join(dir, "memory.high")
	v1Lim := filepath.Join(dir, "memory.limit_in_bytes")
	meminfo := filepath.Join(dir, "meminfo")

	_ = os.WriteFile(meminfo, []byte("MemTotal:        4194304 kB\nMemFree: 1000 kB\n"), 0o644)

	// 1. cgroup v2 hard limit 256MiB.
	_ = os.WriteFile(v2Max, []byte("268435456\n"), 0o644)
	_ = os.WriteFile(v2High, []byte("max\n"), 0o644)
	d := detectMemoryLimitFrom(v2Max, v2High, v1Lim, meminfo)
	if !d.ContainerCapped || d.Source != "cgroup-v2" || d.Bytes != 256*MiB {
		t.Fatalf("unexpected cgroup-v2 detection: %+v", d)
	}

	// 2. cgroup v2 unlimited ("max") -> falls back to cgroup v1 192MiB.
	_ = os.WriteFile(v2Max, []byte("max\n"), 0o644)
	_ = os.WriteFile(v1Lim, []byte("201326592\n"), 0o644)
	d = detectMemoryLimitFrom(v2Max, v2High, v1Lim, meminfo)
	if !d.ContainerCapped || d.Source != "cgroup-v1" || d.Bytes != 192*MiB {
		t.Fatalf("unexpected cgroup-v1 detection: %+v", d)
	}

	// 3. cgroup v1 sentinel unlimited -> falls back to /proc/meminfo 4GiB (uncapped).
	_ = os.WriteFile(v1Lim, []byte("9223372036854771712\n"), 0o644)
	d = detectMemoryLimitFrom(v2Max, v2High, v1Lim, meminfo)
	if d.ContainerCapped || d.Source != "meminfo" || d.Bytes != 4*GiB {
		t.Fatalf("unexpected meminfo fallback detection: %+v", d)
	}
}

func TestComputeBudgetContainerAndOverrides(t *testing.T) {
	// 128MiB capped container: tight memory mode, 1P glashd, generous headroom for mmap.
	b128 := ComputeBudget(DetectedLimit{Bytes: 128 * MiB, Source: "cgroup-v2", ContainerCapped: true}, nil)
	if !b128.TightMemory || b128.GlashLimitBytes != 12*MiB || b128.GlashMaxProcs != 1 || b128.HelperMaxProcs != 1 {
		t.Fatalf("unexpected 128MiB budget: %+v", b128)
	}
	if b128.MihomoLimitBytes+b128.GlashLimitBytes >= 112*MiB {
		t.Fatalf("128MiB budget leaves insufficient OS/mmap headroom: %+v", b128)
	}

	// 256MiB capped container: glashd(16MiB) + mihomo + 20% headroom fits safely within 256MiB.
	b := ComputeBudget(DetectedLimit{Bytes: 256 * MiB, Source: "cgroup-v2", ContainerCapped: true}, nil)
	if !b.TightMemory || b.GlashLimitBytes != 16*MiB || b.GlashMaxProcs != 2 {
		t.Fatalf("expected 16MiB/2P for glashd in 256MiB container, got %+v", b)
	}
	if b.MihomoLimitBytes <= 150*MiB || b.MihomoLimitBytes+b.GlashLimitBytes >= 210*MiB {
		t.Fatalf("unexpected mihomo budget in 256MiB container: %+v", b)
	}
	if b.MihomoGOGC != 60 || b.HelperGOGC != 20 || b.HelperLimitBytes > 32*MiB {
		t.Fatalf("unexpected GOGC/helper targets in 256MiB container: %+v", b)
	}

	// Explicit overrides take precedence.
	env := map[string]string{
		"GLASH_MEM_LIMIT":  "20MiB",
		"MIHOMO_MEM_LIMIT": "180MiB",
		"GLASH_GOGC":       "30",
		"MIHOMO_GOGC":      "40",
	}
	b2 := ComputeBudget(DetectedLimit{Bytes: 4 * GiB, Source: "meminfo"}, func(k string) string { return env[k] })
	if b2.GlashLimitBytes != 20*MiB || b2.MihomoLimitBytes != 180*MiB || b2.GlashGOGC != 30 || b2.MihomoGOGC != 40 {
		t.Fatalf("overrides not respected: %+v", b2)
	}

	// ApplySubprocessEnv replaces existing GOMEMLIMIT and GOGC cleanly.
	childEnv := ApplySubprocessEnv([]string{"PATH=/usr/bin", "GOMEMLIMIT=999MiB", "GOGC=100"}, 180*MiB, 40)
	joined := strings.Join(childEnv, "\n")
	if strings.Contains(joined, "999MiB") || !strings.Contains(joined, "GOMEMLIMIT=180MiB") || !strings.Contains(joined, "GOGC=40") {
		t.Fatalf("unexpected subprocess env: %v", childEnv)
	}

	// Helper env forces GOMAXPROCS=1 even when parent env had GOMAXPROCS=16.
	helperEnv := ApplySubprocessEnvWithProcs([]string{"GOMAXPROCS=16", "GOMEMLIMIT=512MiB"}, 32*MiB, 20, 1, true)
	hJoined := strings.Join(helperEnv, "\n")
	if strings.Contains(hJoined, "GOMAXPROCS=16") || !strings.Contains(hJoined, "GOMAXPROCS=1") {
		t.Fatalf("expected helper env to force GOMAXPROCS=1, got %v", helperEnv)
	}

	// Non-forced subprocess preserves explicit GOMAXPROCS.
	mihomoEnv := ApplySubprocessEnvWithProcs([]string{"GOMAXPROCS=4"}, 128*MiB, 60, 2, false)
	if !strings.Contains(strings.Join(mihomoEnv, "\n"), "GOMAXPROCS=4") {
		t.Fatalf("expected explicit GOMAXPROCS=4 to be preserved, got %v", mihomoEnv)
	}
}

func TestReadCgroupWorkingSetAndHelperSerialization(t *testing.T) {
	dir := t.TempDir()
	v2Cur := filepath.Join(dir, "memory.current")
	v2Stat := filepath.Join(dir, "memory.stat")
	_ = os.WriteFile(v2Cur, []byte("209715200\n"), 0o644) // 200 MiB
	_ = os.WriteFile(v2Stat, []byte("anon 104857600\ninactive_file 52428800\n"), 0o644)

	ws, src, ok := readCgroupWorkingSetFrom(v2Cur, v2Stat, "", "")
	if !ok || src != "cgroup-v2" || ws != 150*MiB {
		t.Fatalf("expected 150MiB working set (200 - 50 inactive_file), got ws=%d src=%q ok=%v", ws, src, ok)
	}

	// Helper semaphore allows only 1 concurrent holder and honors context cancellation.
	release, err := AcquireHelperSlot(context.Background())
	if err != nil {
		t.Fatalf("AcquireHelperSlot failed: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := AcquireHelperSlot(ctx); err == nil {
		t.Fatal("expected second concurrent AcquireHelperSlot to block until timeout")
	}
	release()

	release2, err := AcquireHelperSlot(context.Background())
	if err != nil {
		t.Fatalf("AcquireHelperSlot after release failed: %v", err)
	}
	release2()

	// Pressure hook executes on TriggerPressureRelief and stops firing after unregister.
	var called atomic.Int32
	unreg := RegisterPressureHook(func() { called.Add(1) })
	TriggerPressureRelief(true)
	if called.Load() != 1 {
		t.Fatalf("expected pressure hook called once, got %d", called.Load())
	}
	unreg()
	unreg() // idempotent
	TriggerPressureRelief(true)
	if called.Load() != 1 {
		t.Fatalf("expected unregistered pressure hook not to fire again, got %d", called.Load())
	}
}

func TestAndroidMobileAndDesktopBudgets(t *testing.T) {
	// 1. Android GOOS automatically gets the tight mobile profile even with large physical RAM.
	androidB := computeBudgetForOS("android", 8, DetectedLimit{Bytes: 8 * GiB, Source: "meminfo"}, nil)
	if androidB.Profile != "mobile" || !androidB.LowMemoryMode || !androidB.TightMemory {
		t.Fatalf("expected mobile tight profile on android, got %+v", androidB)
	}
	if androidB.GlashLimitBytes != 16*MiB || androidB.GlashGOGC != 30 || androidB.GlashMaxProcs != 2 {
		t.Fatalf("unexpected android glash budget: %+v", androidB)
	}
	if androidB.MihomoLimitBytes != 64*MiB || androidB.MihomoGOGC != 40 || androidB.MihomoMaxProcs != 2 {
		t.Fatalf("unexpected android mihomo budget: %+v", androidB)
	}
	if androidB.HelperLimitBytes != 32*MiB || androidB.HelperGOGC != 20 || androidB.HelperMaxProcs != 1 {
		t.Fatalf("unexpected android helper budget: %+v", androidB)
	}

	// GLASH_MOBILE=1 also activates mobile profile, while explicit env overrides remain respected.
	mobileEnv := map[string]string{
		"GLASH_MOBILE":     "1",
		"GLASH_MEM_LIMIT":  "12MiB",
		"MIHOMO_MEM_LIMIT": "48MiB",
		"GLASH_GOGC":       "25",
		"MIHOMO_GOGC":      "35",
		"GLASH_MAXPROCS":   "2",
		"MIHOMO_MAXPROCS":  "3",
	}
	mobileOver := computeBudgetForOS("linux", 8, DetectedLimit{Bytes: 8 * GiB, Source: "meminfo"}, func(k string) string { return mobileEnv[k] })
	if !mobileOver.LowMemoryMode || !mobileOver.TightMemory ||
		mobileOver.GlashLimitBytes != 12*MiB || mobileOver.MihomoLimitBytes != 48*MiB ||
		mobileOver.GlashGOGC != 25 || mobileOver.MihomoGOGC != 35 ||
		mobileOver.GlashMaxProcs != 2 || mobileOver.MihomoMaxProcs != 3 {
		t.Fatalf("mobile overrides not honored: %+v", mobileOver)
	}

	// 2. Desktop profile (GLASH_PROFILE=desktop / InitDesktop) gives GUI 96MiB + real Mihomo cap (192-256MiB, never 0).
	deskEnv := map[string]string{"GLASH_PROFILE": "desktop"}
	desk8 := computeBudgetForOS("darwin", 8, DetectedLimit{Bytes: 8 * GiB, Source: "sysctl"}, func(k string) string { return deskEnv[k] })
	if desk8.Profile != "desktop" || desk8.GlashLimitBytes != 96*MiB || desk8.GlashGOGC != 50 || desk8.GlashMaxProcs != 4 {
		t.Fatalf("unexpected desktop glash budget: %+v", desk8)
	}
	if desk8.MihomoLimitBytes != 192*MiB || desk8.MihomoGOGC != 60 || desk8.MihomoMaxProcs != 4 {
		t.Fatalf("unexpected 8GiB desktop mihomo budget: %+v", desk8)
	}

	desk16 := computeBudgetForOS("windows", 2, DetectedLimit{Bytes: 16 * GiB, Source: "winapi"}, func(k string) string { return deskEnv[k] })
	if desk16.GlashMaxProcs != 2 || desk16.MihomoMaxProcs != 2 || desk16.MihomoLimitBytes != 256*MiB {
		t.Fatalf("unexpected 2-core 16GiB desktop budget: %+v", desk16)
	}

	// Even when host RAM detection fails (Bytes=0), MihomoLimitBytes is NEVER 0 (uncapped).
	for _, goos := range []string{"darwin", "windows", "linux", "android"} {
		b := computeBudgetForOS(goos, 4, DetectedLimit{Source: "none"}, nil)
		if b.MihomoLimitBytes <= 0 {
			t.Fatalf("MihomoLimitBytes must never be 0 on %s, got %+v", goos, b)
		}
	}

	// 3. InitDesktop applies desktop profile and lock-free runtime/metrics SampleMemoryPressure succeeds.
	t.Cleanup(func() { Init() })
	gotDesktop := InitDesktop()
	if gotDesktop.Profile != "desktop" || gotDesktop.GlashLimitBytes != 96*MiB || gotDesktop.MihomoLimitBytes < 192*MiB {
		t.Fatalf("InitDesktop unexpected budget: %+v", gotDesktop)
	}
	sample := SampleMemoryPressure(gotDesktop)
	if sample.Source != "go-heap" || sample.WorkingSetBytes <= 0 || sample.LimitBytes != gotDesktop.GlashLimitBytes {
		t.Fatalf("unexpected runtime/metrics pressure sample: %+v", sample)
	}
}
