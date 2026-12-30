package main

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
)

type udpNatKey struct {
	netProto tcpip.NetworkProtocolNumber
	srcAddr  netip.Addr
	srcPort  uint16
}

type udpQueuedPacket struct {
	dstAddr netip.Addr
	dstPort uint16
	data    []byte
	release func()
}

type udpNatTable struct {
	engine      *tunEngine
	stack       *stack.Stack
	ctx         context.Context
	mtu         uint32
	dnsTarget   string
	maxSessions int
	idleTimeout time.Duration
	dnsTimeout  time.Duration
	createdAt   time.Time
	dnsSem      chan struct{}

	closed   atomic.Bool
	mu       sync.Mutex
	sessions map[udpNatKey]*udpNatSession
	wg       sync.WaitGroup
}

func newUDPNatTable(engine *tunEngine, s *stack.Stack, ctx context.Context, mtu uint32, dnsTarget string) *udpNatTable {
	maxSess := engine.maxUDPSessions
	if maxSess <= 0 {
		maxSess = tunMaxUDPSessions
	}
	idleTO := engine.udpIdleTimeout
	if idleTO <= 0 {
		idleTO = tunUDPIdleTimeout
	}
	dnsTO := engine.dnsUDPTimeout
	if dnsTO <= 0 {
		dnsTO = tunDNSUDPTimeout
	}
	return &udpNatTable{
		engine:      engine,
		stack:       s,
		ctx:         ctx,
		mtu:         mtu,
		dnsTarget:   dnsTarget,
		maxSessions: maxSess,
		idleTimeout: idleTO,
		dnsTimeout:  dnsTO,
		createdAt:   time.Now(),
		dnsSem:      make(chan struct{}, tunMaxDNSSessions),
		sessions:    make(map[udpNatKey]*udpNatSession),
	}
}

// Close marks the table closed under t.mu before waiting on t.wg so concurrent
// UDP/DNS packet handlers checking t.closed + calling t.wg.Add(1) under t.mu
// can never race t.wg.Wait().
func (t *udpNatTable) Close() {
	t.mu.Lock()
	if t.closed.Swap(true) {
		t.mu.Unlock()
		return
	}
	toClose := make([]*udpNatSession, 0, len(t.sessions))
	for k, s := range t.sessions {
		toClose = append(toClose, s)
		delete(t.sessions, k)
	}
	t.mu.Unlock()

	for _, s := range toClose {
		s.close()
	}
	t.wg.Wait()
}

func (t *udpNatTable) TrimIdle(maxIdle time.Duration) int {
	if maxIdle <= 0 || t.closed.Load() {
		return 0
	}
	nowRel := time.Since(t.createdAt)
	var evicted []*udpNatSession
	t.mu.Lock()
	for k, s := range t.sessions {
		if nowRel-time.Duration(s.lastActiveNs.Load()) >= maxIdle {
			evicted = append(evicted, s)
			delete(t.sessions, k)
		}
	}
	t.mu.Unlock()
	for _, s := range evicted {
		s.close()
	}
	return len(evicted)
}

func (t *udpNatTable) removeSession(s *udpNatSession) {
	t.mu.Lock()
	if cur, ok := t.sessions[s.key]; ok && cur == s {
		delete(t.sessions, s.key)
	}
	t.mu.Unlock()
}

// HandlePacket is registered via stack.SetTransportProtocolHandler(udp.ProtocolNumber, ...).
// It copies the payload synchronously so gVisor immediately recycles pkt back to its pools.
func (t *udpNatTable) HandlePacket(id stack.TransportEndpointID, pkt *stack.PacketBuffer) bool {
	if t.closed.Load() {
		return true
	}

	hdr := header.UDP(pkt.TransportHeader().Slice())
	netHdr := pkt.Network()
	lengthValid, csumValid := header.UDPValid(
		hdr,
		func() uint16 { return pkt.Data().Checksum() },
		uint16(pkt.Data().Size()),
		pkt.NetworkProtocolNumber,
		netHdr.SourceAddress(),
		netHdr.DestinationAddress(),
		pkt.RXChecksumValidated,
	)
	if !lengthValid || !csumValid {
		return true
	}

	srcAddr, ok := netip.AddrFromSlice(id.RemoteAddress.AsSlice())
	if !ok {
		return true
	}
	dstAddr, ok := netip.AddrFromSlice(id.LocalAddress.AsSlice())
	if !ok {
		return true
	}
	srcAddr = srcAddr.Unmap()
	dstAddr = dstAddr.Unmap()
	srcPort := id.RemotePort
	dstPort := id.LocalPort

	// UDP port 53 -> fast bounded single-cycle DNS hijack.
	if dstPort == 53 {
		t.handleDNSPacket(pkt.NetworkProtocolNumber, srcAddr, srcPort, dstAddr, pkt)
		return true
	}

	// Drop non-53 probes to our virtual VPN DNS IP (e.g. QUIC/DoQ :443/:853 probes).
	if isVirtualVpnDNS(dstAddr) {
		return true
	}

	dataSize := pkt.Data().Size()
	if dataSize <= 0 || dataSize > maxSocks5UDPPayload {
		return true
	}

	buf, release := acquireUDPPayloadBuf(dataSize)
	w := tcpip.SliceWriter(buf[:dataSize])
	n, _ := pkt.Data().ReadTo(&w, true)
	if n <= 0 {
		release()
		return true
	}
	item := udpQueuedPacket{
		dstAddr: dstAddr,
		dstPort: dstPort,
		data:    buf[:n],
		release: release,
	}
	key := udpNatKey{
		netProto: pkt.NetworkProtocolNumber,
		srcAddr:  srcAddr,
		srcPort:  srcPort,
	}
	t.enqueueOrCreateSession(key, item)
	return true
}

func (t *udpNatTable) enqueueOrCreateSession(key udpNatKey, item udpQueuedPacket) {
	t.mu.Lock()
	if t.closed.Load() {
		t.mu.Unlock()
		item.release()
		return
	}
	if sess, ok := t.sessions[key]; ok {
		sess.touch()
		select {
		case sess.txCh <- item:
		default:
			item.release()
		}
		t.mu.Unlock()
		return
	}

	proxy := t.engine.resolveProxy()
	if !proxy.Running || proxy.SocksAddr == "" {
		t.mu.Unlock()
		item.release()
		return
	}

	evicted := t.evictOldestLocked()

	sessCtx, sessCancel := context.WithCancel(t.ctx)
	newSess := &udpNatSession{
		table:      t,
		key:        key,
		mtu:        t.mtu,
		sessCtx:    sessCtx,
		sessCancel: sessCancel,
		txCh:       make(chan udpQueuedPacket, 16),
		lastDst:    netip.AddrPortFrom(item.dstAddr, item.dstPort),
	}
	newSess.touch()
	newSess.txCh <- item
	t.sessions[key] = newSess
	t.engine.totalUDP.Add(1)
	t.engine.activeUDP.Add(1)
	t.wg.Add(1)
	t.mu.Unlock()

	if evicted != nil {
		evicted.close()
	}
	go t.runSession(newSess, proxy)
}

func (t *udpNatTable) evictOldestLocked() *udpNatSession {
	if len(t.sessions) < t.maxSessions {
		return nil
	}
	var (
		oldestKey udpNatKey
		oldestTS  int64
		found     bool
	)
	for k, candidate := range t.sessions {
		ts := candidate.lastActiveNs.Load()
		if !found || ts < oldestTS {
			oldestKey = k
			oldestTS = ts
			found = true
		}
	}
	if !found {
		return nil
	}
	evicted := t.sessions[oldestKey]
	delete(t.sessions, oldestKey)
	return evicted
}
