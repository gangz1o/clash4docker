package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/tcp"
	"github.com/sagernet/gvisor/pkg/waiter"
)

var (
	// Pooled fixed-size array pointers avoid slice-header boxing allocations on sync.Pool.Put
	// and keep high-concurrency TUN TCP relays well inside Android's 12-16 MiB memguard ceiling.
	tcpCopyBufPool = sync.Pool{
		New: func() any { return new([tunTCPCopyBufSize]byte) },
	}
)

type countingWriter struct {
	w       io.Writer
	global  *atomic.Int64
	perConn *atomic.Int64
}

func (cw countingWriter) Write(p []byte) (int, error) {
	n, err := cw.w.Write(p)
	if n > 0 {
		if cw.global != nil {
			cw.global.Add(int64(n))
		}
		if cw.perConn != nil {
			cw.perConn.Add(int64(n))
		}
	}
	return n, err
}

// readerOnly hides io.WriterTo (e.g. (*net.TCPConn).WriteTo) so io.CopyBuffer
// always uses our pooled 16 KiB buffer instead of falling back to an unpooled io.Copy.
type readerOnly struct {
	io.Reader
}

func (e *tunEngine) handleTCP(ctx context.Context, r *tcp.ForwarderRequest, dnsTarget string) {
	id := r.ID()
	dstIP, ok := netip.AddrFromSlice(id.LocalAddress.AsSlice())
	if !ok {
		r.Complete(true)
		return
	}
	dstIP = dstIP.Unmap()
	dstPort := id.LocalPort

	// Reject non-53 probes to our virtual VPN DNS IP (e.g. Android Private DNS opportunistic DoT :853)
	// with an immediate RST so Android netd falls back to port 53 (Mihomo Fake-IP) in <1ms.
	if isVirtualVpnDNS(dstIP) && dstPort != 53 {
		r.Complete(true)
		return
	}

	// TCP port 53 -> direct forward to Mihomo DNS listener (fallback only when Mihomo is stopped).
	if dstPort == 53 {
		e.handleDNSTCP(ctx, r, dnsTarget)
		return
	}

	proxy := e.resolveProxy()
	if !proxy.Running || (proxy.SocksAddr == "" && proxy.HTTPAddr == "") {
		e.setLastErr("Mihomo 内核未运行或未配置混合/SOCKS 代理端口")
		r.Complete(true)
		return
	}

	dialCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	var (
		upstream net.Conn
		err      error
	)
	if proxy.SocksAddr != "" {
		upstream, err = dialSocks5TCP(dialCtx, proxy.SocksAddr, proxy.Username, proxy.Password, dstIP, dstPort)
	} else {
		upstream, err = dialHTTPConnectTCP(dialCtx, proxy.HTTPAddr, proxy.Username, proxy.Password, dstIP, dstPort)
	}
	cancel()
	if err != nil {
		e.setLastErr("TCP 转发失败: " + err.Error())
		r.Complete(true)
		return
	}

	var wq waiter.Queue
	ep, tcErr := r.CreateEndpoint(&wq)
	if tcErr != nil {
		_ = upstream.Close()
		r.Complete(true)
		return
	}
	r.Complete(false)

	localConn := gonet.NewTCPConn(&wq, ep)
	e.totalTCP.Add(1)
	e.activeTCP.Add(1)
	defer e.activeTCP.Add(-1)

	e.relayTCP(ctx, localConn, upstream)
}

func (e *tunEngine) handleDNSTCP(ctx context.Context, r *tcp.ForwarderRequest, dnsTarget string) {
	e.totalDNS.Add(1)
	ep := e.resolveProxy()
	var target string
	if ep.Running {
		// Never leak plaintext DNS to public fallback while Mihomo is running.
		target = strings.TrimSpace(dnsTarget)
		if target == "" {
			r.Complete(true)
			return
		}
	} else {
		target = e.effectiveDNSFallback()
	}

	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	upstream, err := loopbackDialer.DialContext(dialCtx, "tcp", target)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			e.recordDNSErr(target, err)
		}
		r.Complete(true)
		return
	}

	var wq waiter.Queue
	tcpEP, tcErr := r.CreateEndpoint(&wq)
	if tcErr != nil {
		_ = upstream.Close()
		r.Complete(true)
		return
	}
	r.Complete(false)

	localConn := gonet.NewTCPConn(&wq, tcpEP)
	e.activeTCP.Add(1)
	defer e.activeTCP.Add(-1)
	e.relayTCP(ctx, localConn, upstream)
}

// copyHalfCloseAware copies from srcConn to dst using a pooled 16 KiB buffer.
// Once the peer direction has half-closed and armed a short read deadline on srcConn,
// if data continues flowing we extend the deadline coarsely; if zero bytes arrive
// across the drain window, we break immediately so dead/frozen peers cannot wedge relays.
func copyHalfCloseAware(
	ctx context.Context,
	dst io.Writer,
	srcConn net.Conn,
	connBytes *atomic.Int64,
	halfCloseSnap *atomic.Int64,
	halfCloseTimeout time.Duration,
) {
	bufPtr := tcpCopyBufPool.Get().(*[tunTCPCopyBufSize]byte)
	defer tcpCopyBufPool.Put(bufPtr)

	for {
		_, err := io.CopyBuffer(dst, readerOnly{srcConn}, bufPtr[:])
		if err == nil {
			return
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() && ctx.Err() == nil {
			cur := connBytes.Load()
			prev := halfCloseSnap.Load()
			if cur > prev {
				halfCloseSnap.Store(cur)
				_ = srcConn.SetReadDeadline(time.Now().Add(halfCloseTimeout))
				continue
			}
		}
		return
	}
}

func (e *tunEngine) relayTCP(ctx context.Context, client *gonet.TCPConn, upstream net.Conn) {
	defer client.Close()
	// Always clear gonet deadline timers before Close() so no AfterFunc timers linger in heap.
	defer client.SetDeadline(time.Time{})
	defer upstream.Close()

	// Cancel blocked reads if TUN session is torn down without spawning a dedicated watcher goroutine.
	stopCancel := context.AfterFunc(ctx, func() {
		_ = client.Close()
		_ = upstream.Close()
	})
	defer stopCancel()

	halfCloseTimeout := tunTCPHalfCloseTimeout
	if halfCloseTimeout <= 0 {
		halfCloseTimeout = 5 * time.Second
	}

	var (
		connTx        atomic.Int64
		connRx        atomic.Int64
		txSnapAtRxEnd atomic.Int64
		rxSnapAtTxEnd atomic.Int64
		wg            sync.WaitGroup
	)
	wg.Add(1)

	// App -> Proxy (Tx) on a single helper goroutine.
	go func() {
		defer wg.Done()
		copyHalfCloseAware(
			ctx,
			countingWriter{w: upstream, global: &e.bytesTx, perConn: &connTx},
			client,
			&connTx,
			&txSnapAtRxEnd,
			halfCloseTimeout,
		)
		if cw, ok := upstream.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		rxSnapAtTxEnd.Store(connRx.Load())
		_ = upstream.SetReadDeadline(time.Now().Add(halfCloseTimeout))
	}()

	// Proxy -> App (Rx) directly on the caller goroutine (2 goroutines total per TCP flow).
	copyHalfCloseAware(
		ctx,
		countingWriter{w: client, global: &e.bytesRx, perConn: &connRx},
		upstream,
		&connRx,
		&rxSnapAtTxEnd,
		halfCloseTimeout,
	)
	_ = client.CloseWrite()
	txSnapAtRxEnd.Store(connTx.Load())
	_ = client.SetReadDeadline(time.Now().Add(halfCloseTimeout))

	wg.Wait()
}
