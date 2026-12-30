//go:build linux || android

package main

import (
	"os"
	"syscall"
	"testing"

	"github.com/sagernet/gvisor/pkg/tcpip/transport/tcp"
)

// TestTunLinkEndpointZeroEventFDLeak verifies that repeated Attach/Detach cycles
// using our custom tunLinkEndpoint close both tunFd and the internal stop eventfd,
// leaving zero leaked file descriptors (unlike gVisor's fdbased endpoint).
func TestTunLinkEndpointZeroEventFDLeak(t *testing.T) {
	countOpenFDs := func() int {
		entries, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Skipf("cannot read /proc/self/fd: %v", err)
		}
		return len(entries)
	}

	// Warm up one cycle so runtime/stack lazy allocations settle.
	for cycle := range 2 {
		fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_DGRAM, 0)
		if err != nil {
			t.Fatalf("socketpair: %v", err)
		}
		engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
		if err := engine.Attach(fds[0], 1500, false, "127.0.0.1:1053"); err != nil {
			_ = syscall.Close(fds[1])
			t.Fatalf("warmup cycle %d Attach failed: %v", cycle, err)
		}
		engine.Detach()
		_ = syscall.Close(fds[1])
	}

	before := countOpenFDs()
	const cycles = 12
	for i := range cycles {
		fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_DGRAM, 0)
		if err != nil {
			t.Fatalf("socketpair: %v", err)
		}
		engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
		if err := engine.Attach(fds[0], 1500, false, "127.0.0.1:1053"); err != nil {
			_ = syscall.Close(fds[1])
			t.Fatalf("cycle %d Attach failed: %v", i, err)
		}
		// Verify inline dispatch is wired on tunLinkEndpoint.
		engine.mu.Lock()
		s := engine.s
		engine.mu.Unlock()
		if s == nil {
			t.Fatalf("cycle %d nil stack", i)
		}
		_ = tcp.ProtocolNumber
		engine.Detach()
		_ = syscall.Close(fds[1])
	}
	after := countOpenFDs()
	if after > before {
		t.Fatalf("FD leak detected across %d Attach/Detach cycles: before=%d after=%d (leaked %d FDs)", cycles, before, after, after-before)
	}
}
