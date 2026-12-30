//go:build linux || android

package memguard

func detectPlatformMemoryLimit() DetectedLimit {
	return detectMemoryLimitFrom(
		"/sys/fs/cgroup/memory.max",
		"/sys/fs/cgroup/memory.high",
		"/sys/fs/cgroup/memory/memory.limit_in_bytes",
		"/proc/meminfo",
	)
}
