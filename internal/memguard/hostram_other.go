//go:build !linux && !android && !darwin && !windows

package memguard

func detectPlatformMemoryLimit() DetectedLimit {
	return DetectedLimit{Source: "none"}
}
