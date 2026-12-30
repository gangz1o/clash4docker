package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/gvisor/pkg/tcpip/header"
)

type udpNatSession struct {
	table        *udpNatTable
	key          udpNatKey
	mtu          uint32
	sessCtx      context.Context
	sessCancel   context.CancelFunc
	lastActiveNs atomic.Int64 // monotonic duration since table.createdAt

	txCh chan udpQueuedPacket

	mu        sync.Mutex
	socksUDP  *socks5UDPConn
	lastDst   netip.AddrPort
	closed    bool
	closeOnce sync.Once
}

func (s *udpNatSession) touch() {
	s.lastActiveNs.Store(int64(time.Since(s.table.createdAt)))
}

func (s *udpNatSession) close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		conn := s.socksUDP
		s.mu.Unlock()

		s.sessCancel()
		if conn != nil {
			_ = conn.Close()
		}
	})
}

func (s *udpNatSession) drainQueue() {
	for {
		select {
		case item := <-s.txCh:
			if item.release != nil {
				item.release()
			}
		default:
			return
		}
	}
}

func (t *udpNatTable) runSession(sess *udpNatSession, proxy proxyEndpoint) {
	defer t.wg.Done()
	defer t.engine.activeUDP.Add(-1)
	defer func() {
		t.removeSession(sess)
		sess.close()
		sess.drainQueue()
	}()

	dialCtx, cancelDial := context.WithTimeout(sess.sessCtx, 8*time.Second)
	socksUDP, err := dialSocks5UDP(dialCtx, proxy.SocksAddr, proxy.Username, proxy.Password)
	cancelDial()
	if err != nil {
		if sess.sessCtx.Err() == nil {
			t.engine.setLastErr("UDP 转发失败: " + err.Error())
		}
		return
	}

	sess.mu.Lock()
	if sess.closed {
		sess.mu.Unlock()
		_ = socksUDP.Close()
		return
	}
	sess.socksUDP = socksUDP
	sess.mu.Unlock()

	var subWG sync.WaitGroup
	subWG.Add(2)
	go func() {
		defer subWG.Done()
		socksUDP.watchControl(sess.close)
	}()
	go func() {
		defer subWG.Done()
		t.runSessionTx(sess, socksUDP)
	}()

	t.runSessionRx(sess, socksUDP)

	t.removeSession(sess)
	sess.close()
	subWG.Wait()
}

func (t *udpNatTable) runSessionTx(sess *udpNatSession, socksUDP *socks5UDPConn) {
	for {
		select {
		case <-sess.sessCtx.Done():
			return
		case item := <-sess.txCh:
			sess.mu.Lock()
			sess.lastDst = netip.AddrPortFrom(item.dstAddr, item.dstPort)
			sess.mu.Unlock()

			err := socksUDP.WritePacket(item.dstAddr, item.dstPort, item.data)
			n := len(item.data)
			if item.release != nil {
				item.release()
			}
			if err != nil {
				sess.close()
				return
			}
			sess.touch()
			t.engine.bytesTx.Add(int64(n))
		}
	}
}

func (t *udpNatTable) runSessionRx(sess *udpNatSession, socksUDP *socks5UDPConn) {
	bufSize := int(sess.mtu) + 64
	if bufSize < tunUDPSmallBufSize {
		bufSize = tunUDPSmallBufSize
	}
	buf, release := acquireUDPPayloadBuf(bufSize)
	defer release()

	// Coarse idle deadline: only refreshed on timeout if traffic occurred since the last deadline,
	// eliminating per-packet SetReadDeadline syscalls and runtime timer allocations.
	_ = socksUDP.SetReadDeadline(time.Now().Add(t.idleTimeout))
	for {
		payload, remoteAP, err := socksUDP.ReadPacket(buf, 0)
		if err != nil {
			if sess.sessCtx.Err() != nil {
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				idle := time.Since(t.createdAt) - time.Duration(sess.lastActiveNs.Load())
				if idle >= t.idleTimeout {
					return
				}
				rem := t.idleTimeout - idle
				if rem < time.Millisecond {
					rem = time.Millisecond
				}
				_ = socksUDP.SetReadDeadline(time.Now().Add(rem))
				continue
			}
			return
		}
		if len(payload) == 0 {
			continue
		}
		sess.touch()

		srcAP := resolveUDPReplySource(sess, remoteAP)
		if !srcAP.IsValid() {
			continue
		}
		if err := writeUDPToStack(t.stack, sess.key.netProto, srcAP.Addr(), srcAP.Port(), sess.key.srcAddr, sess.key.srcPort, payload); err == nil {
			t.engine.bytesRx.Add(int64(len(payload)))
		}
	}
}

func resolveUDPReplySource(sess *udpNatSession, remoteAP netip.AddrPort) netip.AddrPort {
	if remoteAP.IsValid() && remoteAP.Port() != 0 {
		u := remoteAP.Addr().Unmap()
		if !u.IsUnspecified() &&
			((sess.key.netProto == header.IPv4ProtocolNumber && u.Is4()) ||
				(sess.key.netProto == header.IPv6ProtocolNumber && u.Is6())) {
			return netip.AddrPortFrom(u, remoteAP.Port())
		}
	}
	sess.mu.Lock()
	fallback := sess.lastDst
	sess.mu.Unlock()
	return fallback
}
