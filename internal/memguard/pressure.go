package memguard

import (
	"bufio"
	"context"
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// MemoryPressureSample captures an instantaneous cgroup working-set / Go heap reading.
type MemoryPressureSample struct {
	WorkingSetBytes int64
	LimitBytes      int64
	UsedPercent     int
	HighPressure    bool
	Source          string
}

type pressureHookEntry struct {
	id uint64
	fn func()
}

var (
	lastPressureUnixNano atomic.Int64

	hooksMu       sync.RWMutex
	nextHookID    uint64
	pressureHooks []pressureHookEntry

	watchdogMu     sync.Mutex
	watchdogCancel context.CancelFunc
)

// RegisterPressureHook registers a lightweight callback invoked when cgroup working-set
// or glashd heap pressure approaches its ceiling (e.g. to flush optional caches or idle conns).
// Returns an idempotent unregister function that removes the hook.
func RegisterPressureHook(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	hooksMu.Lock()
	nextHookID++
	id := nextHookID
	pressureHooks = append(pressureHooks, pressureHookEntry{id: id, fn: fn})
	hooksMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			hooksMu.Lock()
			for i, entry := range pressureHooks {
				if entry.id == id {
					copy(pressureHooks[i:], pressureHooks[i+1:])
					pressureHooks[len(pressureHooks)-1] = pressureHookEntry{}
					pressureHooks = pressureHooks[:len(pressureHooks)-1]
					break
				}
			}
			hooksMu.Unlock()
		})
	}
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
	hooks := make([]func(), len(pressureHooks))
	for i, entry := range pressureHooks {
		hooks[i] = entry.fn
	}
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

// SampleMemoryPressure reads current cgroup working-set memory (subtracting reclaimable inactive_file)
// and falls back to lock-free Go runtime/metrics heap+stack accounting vs GlashLimitBytes.
func SampleMemoryPressure(b Budget) MemoryPressureSample {
	if (runtime.GOOS == "linux" || runtime.GOOS == "android") && b.Detected.ContainerCapped && b.Detected.Bytes > 0 {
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
		inuse := readGoHeapWorkingSetBytes()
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

// readGoHeapWorkingSetBytes samples Go heap objects, stacks, and unused heap spans
// using lock-free runtime/metrics (zero STW pause unlike runtime.ReadMemStats).
func readGoHeapWorkingSetBytes() int64 {
	samples := [3]metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/stacks:bytes"},
		{Name: "/memory/classes/heap/unused:bytes"},
	}
	metrics.Read(samples[:])
	var total uint64
	for _, s := range samples {
		if s.Value.Kind() == metrics.KindUint64 {
			total += s.Value.Uint64()
		}
	}
	return int64(total)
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
