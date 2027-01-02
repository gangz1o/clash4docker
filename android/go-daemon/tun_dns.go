package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
)

var (
	dnsUDPBufPool = sync.Pool{
		New: func() any { return new([tunDNSUDPBufSize]byte) },
	}

	virtualVpnDNSv4 = netip.MustParseAddr("198.19.0.2")
	virtualVpnDNSv6 = netip.MustParseAddr("fdfe:dcba:9876::2")
)

func isVirtualVpnDNS(ip netip.Addr) bool {
	u := ip.Unmap()
	return u == virtualVpnDNSv4 || u == virtualVpnDNSv6
}

func (e *tunEngine) recordDNSErr(target string, err error) {
	if err == nil {
		return
	}
	msg := fmt.Sprintf("DNS 转发到 %s 失败: %v", target, err)
	e.setLastErr(msg)
	now := time.Now().UnixNano()
	prev := e.lastDNSErrLogNs.Load()
	if now-prev >= int64(10*time.Second) && e.lastDNSErrLogNs.CompareAndSwap(prev, now) {
		log.Printf("[glash-android] %s", msg)
	}
}

// SetFallbackDNS updates the standby DNS target used only when Mihomo is stopped,
// reusing compiler.FilterAndroidSystemDNS so IP filtering rules stay single-sourced.
func (e *tunEngine) SetFallbackDNS(servers []string) {
	picked := ""
	if cleaned := compiler.FilterAndroidSystemDNS(servers); len(cleaned) > 0 {
		first := cleaned[0]
		if _, _, err := net.SplitHostPort(first); err == nil {
			picked = first
		} else {
			picked = net.JoinHostPort(first, "53")
		}
	}
	e.mu.Lock()
	e.dynamicDNSFallback = picked
	e.mu.Unlock()
}

func (e *tunEngine) effectiveDNSFallback() string {
	if s := strings.TrimSpace(e.dnsFallbackServer); s != "" {
		return s
	}
	e.mu.Lock()
	dyn := e.dynamicDNSFallback
	e.mu.Unlock()
	if dyn != "" {
		return dyn
	}
	return tunDNSFallbackServer
}

func (t *udpNatTable) handleDNSPacket(
	netProto tcpip.NetworkProtocolNumber,
	srcAddr netip.Addr, srcPort uint16,
	dstAddr netip.Addr,
	pkt *stack.PacketBuffer,
) {
	dataSize := pkt.Data().Size()
	if dataSize <= 0 || dataSize > tunDNSUDPBufSize {
		return
	}
	select {
	case t.dnsSem <- struct{}{}:
	default:
		return
	}

	bufPtr := dnsUDPBufPool.Get().(*[tunDNSUDPBufSize]byte)
	w := tcpip.SliceWriter(bufPtr[:dataSize])
	n, _ := pkt.Data().ReadTo(&w, true)
	if n <= 0 {
		dnsUDPBufPool.Put(bufPtr)
		<-t.dnsSem
		return
	}

	// Guard t.closed check + t.wg.Add(1) under t.mu so Close() cannot call
	// t.wg.Wait() concurrently with t.wg.Add(1).
	t.mu.Lock()
	if t.closed.Load() {
		t.mu.Unlock()
		dnsUDPBufPool.Put(bufPtr)
		<-t.dnsSem
		return
	}
	t.wg.Add(1)
	t.mu.Unlock()

	t.engine.totalDNS.Add(1)
	t.engine.activeUDP.Add(1)
	t.engine.bytesTx.Add(int64(n))

	go t.runDNSQuery(netProto, srcAddr, srcPort, dstAddr, bufPtr, n)
}

func (t *udpNatTable) runDNSQuery(
	netProto tcpip.NetworkProtocolNumber,
	srcAddr netip.Addr, srcPort uint16,
	dstAddr netip.Addr,
	bufPtr *[tunDNSUDPBufSize]byte,
	n int,
) {
	defer t.wg.Done()
	defer t.engine.activeUDP.Add(-1)
	defer func() { <-t.dnsSem }()
	defer dnsUDPBufPool.Put(bufPtr)

	if t.ctx.Err() != nil {
		return
	}

	// Preserve query bytes on the stack (<=512B for >99.9% of UDP DNS) so the single
	// pooled 4 KiB buffer can receive the response without clobbering the query slice.
	var (
		qStack   [512]byte
		query    []byte
		respBuf  []byte
		extraPut func()
	)
	if n <= len(qStack) {
		copy(qStack[:n], bufPtr[:n])
		query = qStack[:n]
		respBuf = bufPtr[:]
	} else {
		query = bufPtr[:n]
		respPtr := dnsUDPBufPool.Get().(*[tunDNSUDPBufSize]byte)
		respBuf = respPtr[:]
		extraPut = func() { dnsUDPBufPool.Put(respPtr) }
	}
	if extraPut != nil {
		defer extraPut()
	}

	// Privacy & Fake-IP invariant: NEVER fall back to plaintext public DNS (223.5.5.5:53)
	// while Mihomo is running; fallback is only permitted when !ep.Running.
	ep := t.engine.resolveProxy()
	var target string
	if ep.Running {
		target = strings.TrimSpace(t.dnsTarget)
		if target == "" {
			return
		}
	} else {
		target = t.engine.effectiveDNSFallback()
	}

	rn, err := t.exchangeDNSUDP(target, query, respBuf)
	if err != nil {
		if t.ctx.Err() == nil {
			t.engine.recordDNSErr(target, err)
		}
		return
	}
	if rn > 0 && t.ctx.Err() == nil {
		if err := writeUDPToStack(t.stack, netProto, dstAddr, 53, srcAddr, srcPort, respBuf[:rn]); err == nil {
			t.engine.bytesRx.Add(int64(rn))
		}
	}
}

func (t *udpNatTable) exchangeDNSUDP(target string, query, respBuf []byte) (int, error) {
	dialCtx, cancelDial := context.WithTimeout(t.ctx, 2*time.Second)
	upstream, err := loopbackDialer.DialContext(dialCtx, "udp", target)
	cancelDial()
	if err != nil {
		return 0, err
	}
	defer upstream.Close()

	stopCancel := context.AfterFunc(t.ctx, func() {
		_ = upstream.Close()
	})
	defer stopCancel()

	_ = upstream.SetDeadline(time.Now().Add(t.dnsTimeout))
	if _, err := upstream.Write(query); err != nil {
		return 0, err
	}
	rn, err := upstream.Read(respBuf)
	if err != nil || rn <= 0 {
		return 0, err
	}
	return rn, nil
}
