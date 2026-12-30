//go:build windows

package memguard

import (
	"syscall"
	"unsafe"
)

type memoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

func detectPlatformMemoryLimit() DetectedLimit {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	var st memoryStatusEx
	st.dwLength = uint32(unsafe.Sizeof(st))
	r1, _, _ := proc.Call(uintptr(unsafe.Pointer(&st)))
	if r1 == 0 || st.ullTotalPhys == 0 || st.ullTotalPhys >= uint64(unlimitedSentinel) {
		return DetectedLimit{Source: "none"}
	}
	return DetectedLimit{
		Bytes:           int64(st.ullTotalPhys),
		Source:          "winapi",
		ContainerCapped: false,
	}
}
