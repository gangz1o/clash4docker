//go:build linux || android

package main

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/sagernet/gvisor/pkg/buffer"
	"github.com/sagernet/gvisor/pkg/rawfile"
	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
	"golang.org/x/sys/unix"
)

var (
	_ stack.LinkEndpoint             = (*tunLinkEndpoint)(nil)
	_ stack.PostDispatchLinkEndpoint = (*tunLinkEndpoint)(nil)
)

// tunLinkEndpoint is a lightweight, single-goroutine stack.LinkEndpoint wrapping
// an Android/Linux TUN file descriptor directly. Unlike gVisor's fdbased endpoint:
//   - it explicitly closes its stop eventfd on teardown (zero eventfd leak per Attach/Detach);
//   - it implements stack.PostDispatchLinkEndpoint so TCP segments dispatch inline without
//     spawning extra processor goroutines;
//   - it allocates a single MTU-sized read buffer instead of fdbased's 64 KiB iovec rings.
type tunLinkEndpoint struct {
	fd      int
	stopEFD int

	mu           sync.RWMutex
	dispatcher   stack.NetworkDispatcher
	postDispatch func()
	mtu          uint32
	addr         tcpip.LinkAddress

	// writeMu is held shared by WritePackets and exclusively during Close() right
	// before the caller closes fd, preventing writes to a closed TUN descriptor.
	writeMu sync.RWMutex

	stopped       atomic.Bool
	stopOnce      sync.Once
	closeStopOnce sync.Once
	wg            sync.WaitGroup
}

func newTunLinkEndpoint(tunFd int, mtu uint32) (stack.LinkEndpoint, func(), error) {
	if err := unix.SetNonblock(tunFd, true); err != nil {
		return nil, nil, fmt.Errorf("set tun fd nonblock: %w", err)
	}
	stopEFD, err := unix.Eventfd(0, unix.EFD_NONBLOCK|unix.EFD_CLOEXEC)
	if err != nil {
		return nil, nil, fmt.Errorf("create tun stop eventfd: %w", err)
	}
	if mtu == 0 {
		mtu = tunDefaultMTU
	}
	ep := &tunLinkEndpoint{
		fd:      tunFd,
		stopEFD: stopEFD,
		mtu:     mtu,
	}
	return ep, ep.Close, nil
}

func (e *tunLinkEndpoint) stop() {
	e.stopped.Store(true)
	e.stopOnce.Do(func() {
		if e.stopEFD >= 0 {
			var inc [8]byte
			inc[0] = 1
			_, _ = unix.Write(e.stopEFD, inc[:])
		}
	})
}

// SetPostDispatch implements stack.PostDispatchLinkEndpoint. Must be called before Attach.
func (e *tunLinkEndpoint) SetPostDispatch(postDispatch func()) bool {
	e.mu.Lock()
	e.postDispatch = postDispatch
	e.mu.Unlock()
	return true
}

func (e *tunLinkEndpoint) Attach(dispatcher stack.NetworkDispatcher) {
	e.mu.Lock()
	if dispatcher == nil {
		e.dispatcher = nil
		e.stop()
		e.mu.Unlock()
		e.Wait()
		return
	}
	if e.dispatcher != nil || e.stopped.Load() {
		e.mu.Unlock()
		return
	}
	e.dispatcher = dispatcher
	postDispatch := e.postDispatch
	mtu := e.mtu
	e.wg.Add(1)
	e.mu.Unlock()

	go func() {
		defer e.wg.Done()
		e.readLoop(dispatcher, postDispatch, mtu)
	}()
}

func (e *tunLinkEndpoint) readLoop(dispatcher stack.NetworkDispatcher, postDispatch func(), mtu uint32) {
	bufSize := int(mtu) + 128
	if bufSize < 4096 {
		bufSize = 4096
	}
	buf := make([]byte, bufSize)

	pollFDs := [2]unix.PollFd{
		{Fd: int32(e.stopEFD), Events: unix.POLLIN},
		{Fd: int32(e.fd), Events: unix.POLLIN},
	}

	for {
		if e.stopped.Load() {
			return
		}
		n, err := unix.Read(e.fd, buf)
		if err != nil {
			if err == unix.EINTR || err == unix.ENOBUFS {
				continue
			}
			if err == unix.EAGAIN || err == unix.EWOULDBLOCK {
				pollFDs[0].Revents = 0
				pollFDs[1].Revents = 0
				_, pErr := unix.Poll(pollFDs[:], -1)
				if pErr == unix.EINTR {
					continue
				}
				if pErr != nil {
					return
				}
				if pollFDs[0].Revents&(unix.POLLIN|unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
					return
				}
				if pollFDs[1].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
					return
				}
				continue
			}
			return
		}
		if n <= 0 {
			continue
		}

		var proto tcpip.NetworkProtocolNumber
		switch buf[0] >> 4 {
		case 4:
			proto = header.IPv4ProtocolNumber
		case 6:
			proto = header.IPv6ProtocolNumber
		default:
			continue
		}

		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
			Payload: buffer.MakeWithData(buf[:n]),
		})
		dispatcher.DeliverNetworkPacket(proto, pkt)
		pkt.DecRef()
		if postDispatch != nil {
			postDispatch()
		}
	}
}

func (e *tunLinkEndpoint) WritePackets(pkts stack.PacketBufferList) (int, tcpip.Error) {
	e.writeMu.RLock()
	defer e.writeMu.RUnlock()

	if e.stopped.Load() {
		return 0, &tcpip.ErrClosedForSend{}
	}

	written := 0
	var iovecsArr [8]unix.Iovec
	for _, pkt := range pkts.AsSlice() {
		views := pkt.AsSlices()
		numIovecs := len(views)
		if numIovecs == 0 {
			written++
			continue
		}
		if numIovecs > rawfile.MaxIovs {
			numIovecs = rawfile.MaxIovs
		}
		iovecs := iovecsArr[:0]
		if numIovecs > len(iovecsArr) {
			iovecs = make([]unix.Iovec, 0, numIovecs)
		}
		for _, v := range views {
			iovecs = rawfile.AppendIovecFromBytes(iovecs, v, numIovecs)
		}
		if len(iovecs) == 0 {
			written++
			continue
		}
		for {
			errno := rawfile.NonBlockingWriteIovec(e.fd, iovecs)
			if errno == 0 {
				break
			}
			if errno == unix.EINTR {
				continue
			}
			return written, tcpip.TranslateErrno(errno)
		}
		written++
	}
	return written, nil
}

func (e *tunLinkEndpoint) IsAttached() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.dispatcher != nil
}

func (e *tunLinkEndpoint) MTU() uint32 {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.mtu
}

func (e *tunLinkEndpoint) SetMTU(mtu uint32) {
	e.mu.Lock()
	e.mtu = mtu
	e.mu.Unlock()
}

func (e *tunLinkEndpoint) MaxHeaderLength() uint16 { return 0 }

func (e *tunLinkEndpoint) LinkAddress() tcpip.LinkAddress {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.addr
}

func (e *tunLinkEndpoint) SetLinkAddress(addr tcpip.LinkAddress) {
	e.mu.Lock()
	e.addr = addr
	e.mu.Unlock()
}

func (e *tunLinkEndpoint) Capabilities() stack.LinkEndpointCapabilities {
	return stack.CapabilityNone
}

func (e *tunLinkEndpoint) Wait() {
	e.wg.Wait()
}

func (e *tunLinkEndpoint) ARPHardwareType() header.ARPHardwareType {
	return header.ARPHardwareNone
}

func (e *tunLinkEndpoint) AddHeader(*stack.PacketBuffer) {}

func (e *tunLinkEndpoint) ParseHeader(*stack.PacketBuffer) bool { return true }

func (e *tunLinkEndpoint) SetOnCloseAction(func()) {}

// Close stops the read loop, drains in-flight WritePackets calls, and closes stopEFD exactly once.
// It intentionally does NOT close e.fd; ownership of the TUN fd stays with tunEngine.Attach.
func (e *tunLinkEndpoint) Close() {
	e.stop()
	e.Wait()

	// Drain any concurrent WritePackets before caller closes e.fd.
	e.writeMu.Lock()
	e.writeMu.Unlock()

	e.closeStopOnce.Do(func() {
		if e.stopEFD >= 0 {
			_ = unix.Close(e.stopEFD)
			e.stopEFD = -1
		}
	})
}
