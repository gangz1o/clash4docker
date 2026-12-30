//go:build darwin

package memguard

import (
	"encoding/binary"
	"syscall"
)

func detectPlatformMemoryLimit() DetectedLimit {
	// syscall.Sysctl strips a trailing NUL byte, so an 8-byte little-endian uint64
	// with MSB 0x00 is returned as 7 bytes; copying into [8]byte restores it cleanly.
	raw, err := syscall.Sysctl("hw.memsize")
	if err != nil || (len(raw) != 7 && len(raw) != 8) {
		return DetectedLimit{Source: "none"}
	}
	var buf [8]byte
	copy(buf[:], raw)
	total := binary.LittleEndian.Uint64(buf[:])
	if total == 0 || total >= uint64(unlimitedSentinel) {
		return DetectedLimit{Source: "none"}
	}
	return DetectedLimit{
		Bytes:           int64(total),
		Source:          "sysctl",
		ContainerCapped: false,
	}
}
