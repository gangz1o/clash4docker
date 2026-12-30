package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv4"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv6"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/icmp"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/tcp"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/udp"
)

const (
	tunNICID             = tcpip.NICID(1)
	tunDefaultMTU        = 1500
	tunTCPMaxInFlight    = 256
	tunTCPReceiveWindow  = 128 * 1024
	tunTCPCopyBufSize    = 16 * 1024
	tunUDPSmallBufSize   = 4 * 1024
	tunUDPMediumBufSize  = 16 * 1024
	tunDNSUDPBufSize     = 4096
	tunMaxUDPSessions    = 256
	tunMaxDNSSessions    = 64
	tunDNSFallbackServer = "223.5.5.5:53"
	tunUDPIdleTimeout    = 60 * time.Second
	tunDNSUDPTimeout     = 5 * time.Second
)

var (
	// Tunable in unit tests for fast, deterministic half-close teardown checks.
	tunTCPHalfCloseTimeout = 5 * time.Second
)

type tunStats struct {
	Attached   bool   `json:"attached"`
	MTU        uint32 `json:"mtu"`
	IPv6       bool   `json:"ipv6"`
	DNSTarget  string `json:"dnsTarget,omitempty"`
	ActiveTCP  int64  `json:"activeTcp"`
	ActiveUDP  int64  `json:"activeUdp"`
	TotalTCP   int64  `json:"totalTcp"`
	TotalUDP   int64  `json:"totalUdp"`
	TotalDNS   int64  `json:"totalDns"`
	BytesTx    int64  `json:"bytesTx"`
	BytesRx    int64  `json:"bytesRx"`
	LastError  string `json:"lastError,omitempty"`
	AttachedAt string `json:"attachedAt,omitempty"`
}

type tunEngine struct {
	resolveProxy func() proxyEndpoint
	defaultDNS   string

	// opMu serializes Attach / AttachLinkEndpoint / Detach so concurrent IPC calls
	// cannot race and leak overwritten gVisor stacks, TUN FDs, or goroutines.
	opMu sync.Mutex

	// mu protects snapshot fields read by Stats() / setLastErr() without blocking
	// behind Attach/Detach teardown.
	mu          sync.Mutex
	s           *stack.Stack
	udpNat      *udpNatTable
	linkCleanup func()
	attached    bool
	mtu         uint32
	ipv6        bool
	dnsTarget   string
	attachedAt  time.Time
	lastErr     string
	sessionCtx  context.Context
	cancelSess  context.CancelFunc

	activeTCP atomic.Int64
	activeUDP atomic.Int64
	totalTCP  atomic.Int64
	totalUDP  atomic.Int64
	totalDNS  atomic.Int64
	bytesTx   atomic.Int64
	bytesRx   atomic.Int64

	// Optional overrides for unit tests; zero values use production defaults.
	newLinkEP         func(tunFd int, mtu uint32) (stack.LinkEndpoint, func(), error)
	closeFD           func(int) error
	maxUDPSessions    int
	udpIdleTimeout    time.Duration
	dnsUDPTimeout     time.Duration
	dnsFallbackServer string
}

func newTunEngine(resolveProxy func() proxyEndpoint, defaultDNS string) *tunEngine {
	return &tunEngine{
		resolveProxy: resolveProxy,
		defaultDNS:   strings.TrimSpace(defaultDNS),
	}
}

// Attach takes ownership of tunFd (when tunFd >= 0) and guarantees it is closed
// exactly once: immediately on any error path, or on Detach() after attachment.
// Callers must not close tunFd after calling Attach.
func (e *tunEngine) Attach(tunFd int, mtu uint32, enableIPv6 bool, dnsTarget string) error {
	if tunFd < 0 {
		return errors.New("invalid tun file descriptor")
	}
	var closeFDOnce sync.Once
	closeFD := func() {
		closeFDOnce.Do(func() {
			if e.closeFD != nil {
				_ = e.closeFD(tunFd)
				return
			}
			_ = syscall.Close(tunFd)
		})
	}
	if mtu == 0 {
		mtu = tunDefaultMTU
	}

	e.opMu.Lock()
	defer e.opMu.Unlock()

	mkLinkEP := e.newLinkEP
	if mkLinkEP == nil {
		mkLinkEP = newTunLinkEndpoint
	}
	linkEP, epCleanup, err := mkLinkEP(tunFd, mtu)
	if err != nil {
		closeFD()
		return err
	}
	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			if epCleanup != nil {
				epCleanup()
			}
			closeFD()
		})
	}
	if err := e.attachLinkEndpointLocked(linkEP, mtu, enableIPv6, dnsTarget, cleanup); err != nil {
		cleanup()
		return err
	}
	log.Printf("[glash-android] TUN 协议栈已挂载 (fd=%d, mtu=%d, ipv6=%v, dns=%s)", tunFd, mtu, enableIPv6, e.Stats().DNSTarget)
	return nil
}

func (e *tunEngine) AttachLinkEndpoint(linkEP stack.LinkEndpoint, mtu uint32, enableIPv6 bool, dnsTarget string, cleanup func()) error {
	e.opMu.Lock()
	defer e.opMu.Unlock()
	return e.attachLinkEndpointLocked(linkEP, mtu, enableIPv6, dnsTarget, cleanup)
}

func (e *tunEngine) attachLinkEndpointLocked(linkEP stack.LinkEndpoint, mtu uint32, enableIPv6 bool, dnsTarget string, cleanup func()) error {
	if linkEP == nil {
		return errors.New("nil link endpoint")
	}
	if mtu == 0 {
		mtu = tunDefaultMTU
	}
	dnsTarget = strings.TrimSpace(dnsTarget)
	if dnsTarget == "" {
		dnsTarget = e.defaultDNS
	}

	// Detach any prior session cleanly first.
	e.detachLocked()

	netProtos := []stack.NetworkProtocolFactory{ipv4.NewProtocol}
	if enableIPv6 {
		netProtos = append(netProtos, ipv6.NewProtocol)
	}
	transProtos := []stack.TransportProtocolFactory{
		tcp.NewProtocol,
		udp.NewProtocol,
		icmp.NewProtocol4,
	}
	if enableIPv6 {
		transProtos = append(transProtos, icmp.NewProtocol6)
	}

	s := stack.New(stack.Options{
		NetworkProtocols:   netProtos,
		TransportProtocols: transProtos,
	})

	// Tighten TCP buffers and teardown timers for Android's tight 12-16 MiB GOMEMLIMIT.
	sackEnabled := tcpip.TCPSACKEnabled(true)
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &sackEnabled)
	rcvBuf := tcpip.TCPReceiveBufferSizeRangeOption{
		Min:     4 * 1024,
		Default: 64 * 1024,
		Max:     256 * 1024,
	}
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &rcvBuf)
	sndBuf := tcpip.TCPSendBufferSizeRangeOption{
		Min:     4 * 1024,
		Default: 64 * 1024,
		Max:     256 * 1024,
	}
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &sndBuf)
	timeWaitTimeout := tcpip.TCPTimeWaitTimeoutOption(5 * time.Second)
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &timeWaitTimeout)
	lingerTimeout := tcpip.TCPLingerTimeoutOption(10 * time.Second)
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &lingerTimeout)
	timeWaitReuse := tcpip.TCPTimeWaitReuseGlobal
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &timeWaitReuse)

	// Enable inline TCP dispatch before CreateNIC attaches linkEP so segments run
	// on the TUN reader goroutine without waking extra processor goroutines.
	tcp.EnableInlineDispatch(s, linkEP)

	if tcErr := s.CreateNIC(tunNICID, linkEP); tcErr != nil {
		s.Destroy()
		return fmt.Errorf("create gvisor NIC: %v", tcErr)
	}
	if tcErr := s.SetPromiscuousMode(tunNICID, true); tcErr != nil {
		s.Destroy()
		return fmt.Errorf("enable promiscuous mode: %v", tcErr)
	}
	if tcErr := s.SetSpoofing(tunNICID, true); tcErr != nil {
		s.Destroy()
		return fmt.Errorf("enable spoofing mode: %v", tcErr)
	}

	routes := []tcpip.Route{
		{Destination: header.IPv4EmptySubnet, NIC: tunNICID},
	}
	if enableIPv6 {
		routes = append(routes, tcpip.Route{Destination: header.IPv6EmptySubnet, NIC: tunNICID})
	}
	s.SetRouteTable(routes)

	sessCtx, cancelSess := context.WithCancel(context.Background())

	// tcp.NewForwarder already invokes the handler in its own goroutine (forwarder.go:93).
	tcpFwd := tcp.NewForwarder(s, tunTCPReceiveWindow, tunTCPMaxInFlight, func(r *tcp.ForwarderRequest) {
		e.handleTCP(sessCtx, r, dnsTarget)
	})
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tcpFwd.HandlePacket)

	// Install bounded UDP NAT handler directly instead of udp.NewForwarder, avoiding
	// the un-DecRef'd PacketBuffer pool leak, initial burst packet race, and gonet timer churn.
	udpNat := newUDPNatTable(e, s, sessCtx, mtu, dnsTarget)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, udpNat.HandlePacket)

	e.mu.Lock()
	e.s = s
	e.udpNat = udpNat
	e.linkCleanup = cleanup
	e.attached = true
	e.mtu = mtu
	e.ipv6 = enableIPv6
	e.dnsTarget = dnsTarget
	e.attachedAt = time.Now().UTC()
	e.lastErr = ""
	e.sessionCtx = sessCtx
	e.cancelSess = cancelSess
	e.mu.Unlock()
	return nil
}

func (e *tunEngine) Detach() {
	e.opMu.Lock()
	defer e.opMu.Unlock()
	e.detachLocked()
}

func (e *tunEngine) detachLocked() {
	e.mu.Lock()
	s := e.s
	udpNat := e.udpNat
	cleanup := e.linkCleanup
	cancel := e.cancelSess
	wasAttached := e.attached

	e.s = nil
	e.udpNat = nil
	e.linkCleanup = nil
	e.attached = false
	e.cancelSess = nil
	e.sessionCtx = nil
	e.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	// Destroy the gVisor stack BEFORE closing udpNat so tunLinkEndpoint.readLoop
	// is completely stopped and no new packets can enter HandlePacket while
	// udpNat.Close() waits on t.wg.Wait().
	if s != nil {
		s.Destroy()
	}
	if udpNat != nil {
		udpNat.Close()
	}
	if cleanup != nil {
		cleanup()
	}
	if wasAttached {
		log.Printf("[glash-android] TUN 协议栈已卸载")
	}
}

// TrimIdleUDP evicts UDP NAT sessions idle for at least maxIdle to reclaim FDs and buffers
// under Android onTrimMemory pressure without disrupting active flows.
func (e *tunEngine) TrimIdleUDP(maxIdle time.Duration) int {
	e.mu.Lock()
	udpNat := e.udpNat
	e.mu.Unlock()
	if udpNat == nil {
		return 0
	}
	return udpNat.TrimIdle(maxIdle)
}

func (e *tunEngine) Stats() tunStats {
	e.mu.Lock()
	st := tunStats{
		Attached:  e.attached,
		MTU:       e.mtu,
		IPv6:      e.ipv6,
		DNSTarget: e.dnsTarget,
		LastError: e.lastErr,
	}
	if !e.attachedAt.IsZero() && e.attached {
		st.AttachedAt = e.attachedAt.Format(time.RFC3339)
	}
	e.mu.Unlock()

	st.ActiveTCP = e.activeTCP.Load()
	st.ActiveUDP = e.activeUDP.Load()
	st.TotalTCP = e.totalTCP.Load()
	st.TotalUDP = e.totalUDP.Load()
	st.TotalDNS = e.totalDNS.Load()
	st.BytesTx = e.bytesTx.Load()
	st.BytesRx = e.bytesRx.Load()
	return st
}

func (e *tunEngine) setLastErr(msg string) {
	e.mu.Lock()
	e.lastErr = msg
	e.mu.Unlock()
}

func (e *tunEngine) effectiveDNSFallback() string {
	if s := strings.TrimSpace(e.dnsFallbackServer); s != "" {
		return s
	}
	return tunDNSFallbackServer
}
