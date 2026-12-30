package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	socks5Version          = 0x05
	socks5AuthNone         = 0x00
	socks5AuthUserPass     = 0x02
	socks5AuthNoAccept     = 0xFF
	socks5CmdConnect       = 0x01
	socks5CmdUDPAssoc      = 0x03
	socks5AtypIPv4         = 0x01
	socks5AtypDomain       = 0x03
	socks5AtypIPv6         = 0x04
	socks5UserPassVer      = 0x01
	maxSocks5UDPPayload    = 65535
	maxSocks5UDPHeader     = 24
	socks5UDPSmallBufSize  = 2048
	socks5UDPMediumBufSize = 16 * 1024
	socks5UDPLargeBufSize  = maxSocks5UDPHeader + maxSocks5UDPPayload
)

var (
	socks5UDPSmallBufPool = sync.Pool{
		New: func() any { return new([socks5UDPSmallBufSize]byte) },
	}
	socks5UDPMediumBufPool = sync.Pool{
		New: func() any { return new([socks5UDPMediumBufSize]byte) },
	}
	socks5UDPLargeBufPool = sync.Pool{
		New: func() any { return new([socks5UDPLargeBufSize]byte) },
	}

	// loopbackDialer disables TCP keepalive (-1) on loopback hops to Mihomo so idle
	// sockets never fire 15s Go default keepalive probes during Android Doze.
	loopbackDialer = net.Dialer{
		KeepAlive: -1,
	}
)

type proxyEndpoint struct {
	SocksAddr string // e.g. "127.0.0.1:7892"
	HTTPAddr  string // fallback for TCP if only HTTP port exists
	Username  string
	Password  string
	Running   bool
}

// socks5Handshake negotiates auth on an already-connected TCP stream to a SOCKS5 server.
func socks5Handshake(conn net.Conn, username, password string) error {
	methods := []byte{socks5AuthNone}
	if username != "" || password != "" {
		methods = append(methods, socks5AuthUserPass)
	}
	req := make([]byte, 0, 2+len(methods))
	req = append(req, socks5Version, byte(len(methods)))
	req = append(req, methods...)
	if _, err := conn.Write(req); err != nil {
		return fmt.Errorf("socks5 greeting write: %w", err)
	}

	var resp [2]byte
	if _, err := io.ReadFull(conn, resp[:]); err != nil {
		return fmt.Errorf("socks5 greeting read: %w", err)
	}
	if resp[0] != socks5Version {
		return fmt.Errorf("socks5 unexpected version 0x%02x", resp[0])
	}
	switch resp[1] {
	case socks5AuthNone:
		return nil
	case socks5AuthUserPass:
		if len(username) > 255 || len(password) > 255 {
			return errors.New("socks5 credentials too long")
		}
		auth := make([]byte, 0, 3+len(username)+len(password))
		auth = append(auth, socks5UserPassVer, byte(len(username)))
		auth = append(auth, username...)
		auth = append(auth, byte(len(password)))
		auth = append(auth, password...)
		if _, err := conn.Write(auth); err != nil {
			return fmt.Errorf("socks5 auth write: %w", err)
		}
		var authResp [2]byte
		if _, err := io.ReadFull(conn, authResp[:]); err != nil {
			return fmt.Errorf("socks5 auth read: %w", err)
		}
		if authResp[1] != 0x00 {
			return errors.New("socks5 username/password authentication rejected")
		}
		return nil
	case socks5AuthNoAccept:
		return errors.New("socks5 server rejected all authentication methods")
	default:
		return fmt.Errorf("socks5 unsupported auth method 0x%02x", resp[1])
	}
}

func appendSocks5Addr(dst []byte, ip netip.Addr, port uint16) ([]byte, error) {
	addr := ip.Unmap()
	if addr.Is4() {
		a4 := addr.As4()
		dst = append(dst, socks5AtypIPv4)
		dst = append(dst, a4[:]...)
	} else if addr.Is6() {
		a16 := addr.As16()
		dst = append(dst, socks5AtypIPv6)
		dst = append(dst, a16[:]...)
	} else {
		return nil, errors.New("invalid target IP address")
	}
	var p [2]byte
	binary.BigEndian.PutUint16(p[:], port)
	dst = append(dst, p[:]...)
	return dst, nil
}

func readSocks5Reply(r io.Reader) (netip.AddrPort, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return netip.AddrPort{}, fmt.Errorf("socks5 reply header: %w", err)
	}
	if hdr[0] != socks5Version {
		return netip.AddrPort{}, fmt.Errorf("socks5 reply version 0x%02x", hdr[0])
	}
	if hdr[1] != 0x00 {
		return netip.AddrPort{}, fmt.Errorf("socks5 request failed (rep=0x%02x)", hdr[1])
	}

	var addr netip.Addr
	switch hdr[3] {
	case socks5AtypIPv4:
		var raw [4]byte
		if _, err := io.ReadFull(r, raw[:]); err != nil {
			return netip.AddrPort{}, err
		}
		addr = netip.AddrFrom4(raw)
	case socks5AtypIPv6:
		var raw [16]byte
		if _, err := io.ReadFull(r, raw[:]); err != nil {
			return netip.AddrPort{}, err
		}
		addr = netip.AddrFrom16(raw)
	case socks5AtypDomain:
		var lenBuf [1]byte
		if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
			return netip.AddrPort{}, err
		}
		domain := make([]byte, int(lenBuf[0]))
		if _, err := io.ReadFull(r, domain); err != nil {
			return netip.AddrPort{}, err
		}
		if parsed, err := netip.ParseAddr(string(domain)); err == nil {
			addr = parsed
		}
	default:
		return netip.AddrPort{}, fmt.Errorf("socks5 unknown reply atyp 0x%02x", hdr[3])
	}

	var portBuf [2]byte
	if _, err := io.ReadFull(r, portBuf[:]); err != nil {
		return netip.AddrPort{}, err
	}
	port := binary.BigEndian.Uint16(portBuf[:])
	if !addr.IsValid() {
		return netip.AddrPort{}, nil
	}
	return netip.AddrPortFrom(addr, port), nil
}

// dialSocks5TCP opens a proxied TCP connection to dstIP:dstPort via a SOCKS5 proxy.
func dialSocks5TCP(ctx context.Context, socksAddr, username, password string, dstIP netip.Addr, dstPort uint16) (net.Conn, error) {
	conn, err := loopbackDialer.DialContext(ctx, "tcp", socksAddr)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	}

	if err := socks5Handshake(conn, username, password); err != nil {
		_ = conn.Close()
		return nil, err
	}

	req := make([]byte, 0, 22)
	req = append(req, socks5Version, socks5CmdConnect, 0x00)
	req, err = appendSocks5Addr(req, dstIP, dstPort)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if _, err := conn.Write(req); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("socks5 connect write: %w", err)
	}
	if _, err := readSocks5Reply(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}

	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

// dialHTTPConnectTCP is a TCP fallback when a profile exposes only an HTTP proxy port.
func dialHTTPConnectTCP(ctx context.Context, httpAddr, username, password string, dstIP netip.Addr, dstPort uint16) (net.Conn, error) {
	conn, err := loopbackDialer.DialContext(ctx, "tcp", httpAddr)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	}

	target := net.JoinHostPort(dstIP.Unmap().String(), strconv.Itoa(int(dstPort)))
	var sb strings.Builder
	sb.WriteString("CONNECT ")
	sb.WriteString(target)
	sb.WriteString(" HTTP/1.1\r\nHost: ")
	sb.WriteString(target)
	sb.WriteString("\r\n")
	if username != "" || password != "" {
		token := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
		sb.WriteString("Proxy-Authorization: Basic ")
		sb.WriteString(token)
		sb.WriteString("\r\n")
	}
	sb.WriteString("\r\n")

	if _, err := io.WriteString(conn, sb.String()); err != nil {
		_ = conn.Close()
		return nil, err
	}

	br := bufio.NewReader(conn)
	statusLine, err := br.ReadString('\n')
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if !strings.Contains(statusLine, " 200") {
		_ = conn.Close()
		return nil, fmt.Errorf("http connect failed: %s", strings.TrimSpace(statusLine))
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			_ = conn.Close()
			return nil, err
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	_ = conn.SetDeadline(time.Time{})
	if br.Buffered() > 0 {
		return &bufferedConn{Conn: conn, br: br}, nil
	}
	return conn, nil
}

type bufferedConn struct {
	net.Conn
	br *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) {
	return c.br.Read(p)
}

func (c *bufferedConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}

// socks5UDPConn wraps a SOCKS5 UDP ASSOCIATE control TCP conn + local UDP relay socket.
type socks5UDPConn struct {
	tcpCtrl   net.Conn
	udpConn   *net.UDPConn
	relayAddr *net.UDPAddr
	closeOnce sync.Once
}

func dialSocks5UDP(ctx context.Context, socksAddr, username, password string) (*socks5UDPConn, error) {
	tcpCtrl, err := loopbackDialer.DialContext(ctx, "tcp", socksAddr)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = tcpCtrl.SetDeadline(deadline)
	} else {
		_ = tcpCtrl.SetDeadline(time.Now().Add(8 * time.Second))
	}

	if err := socks5Handshake(tcpCtrl, username, password); err != nil {
		_ = tcpCtrl.Close()
		return nil, err
	}

	// Request UDP ASSOCIATE with 0.0.0.0:0.
	req := []byte{socks5Version, socks5CmdUDPAssoc, 0x00, socks5AtypIPv4, 0, 0, 0, 0, 0, 0}
	if _, err := tcpCtrl.Write(req); err != nil {
		_ = tcpCtrl.Close()
		return nil, fmt.Errorf("socks5 udp associate write: %w", err)
	}
	bnd, err := readSocks5Reply(tcpCtrl)
	if err != nil {
		_ = tcpCtrl.Close()
		return nil, err
	}
	_ = tcpCtrl.SetDeadline(time.Time{})

	relayIP := bnd.Addr().Unmap()
	if !relayIP.IsValid() || relayIP.IsUnspecified() {
		// Mihomo often replies with 0.0.0.0:<port> meaning the SOCKS5 server's own IP.
		if host, _, splitErr := net.SplitHostPort(socksAddr); splitErr == nil {
			if parsed, parseErr := netip.ParseAddr(strings.Trim(host, "[]")); parseErr == nil {
				relayIP = parsed
			}
		}
		if !relayIP.IsValid() {
			relayIP = netip.MustParseAddr("127.0.0.1")
		}
	}
	if bnd.Port() == 0 {
		_ = tcpCtrl.Close()
		return nil, errors.New("socks5 udp associate returned zero relay port")
	}

	relayAddr := &net.UDPAddr{
		IP:   relayIP.AsSlice(),
		Port: int(bnd.Port()),
	}
	udpNetwork := "udp4"
	if relayIP.Is6() {
		udpNetwork = "udp6"
	}
	udpConn, err := net.DialUDP(udpNetwork, nil, relayAddr)
	if err != nil {
		_ = tcpCtrl.Close()
		return nil, fmt.Errorf("dial socks5 udp relay %s: %w", relayAddr, err)
	}

	return &socks5UDPConn{
		tcpCtrl:   tcpCtrl,
		udpConn:   udpConn,
		relayAddr: relayAddr,
	}, nil
}

func (c *socks5UDPConn) WritePacket(dstIP netip.Addr, dstPort uint16, payload []byte) error {
	need := maxSocks5UDPHeader + len(payload)
	var pkt []byte
	switch {
	case need <= socks5UDPSmallBufSize:
		bufPtr := socks5UDPSmallBufPool.Get().(*[socks5UDPSmallBufSize]byte)
		defer socks5UDPSmallBufPool.Put(bufPtr)
		pkt = bufPtr[:0]
	case need <= socks5UDPMediumBufSize:
		bufPtr := socks5UDPMediumBufPool.Get().(*[socks5UDPMediumBufSize]byte)
		defer socks5UDPMediumBufPool.Put(bufPtr)
		pkt = bufPtr[:0]
	case need <= socks5UDPLargeBufSize:
		bufPtr := socks5UDPLargeBufPool.Get().(*[socks5UDPLargeBufSize]byte)
		defer socks5UDPLargeBufPool.Put(bufPtr)
		pkt = bufPtr[:0]
	default:
		pkt = make([]byte, 0, need)
	}
	pkt = append(pkt, 0x00, 0x00, 0x00) // RSV(2), FRAG(0)
	var err error
	pkt, err = appendSocks5Addr(pkt, dstIP, dstPort)
	if err != nil {
		return err
	}
	pkt = append(pkt, payload...)
	_, err = c.udpConn.Write(pkt)
	return err
}

func (c *socks5UDPConn) SetReadDeadline(t time.Time) error {
	if c.udpConn == nil {
		return net.ErrClosed
	}
	return c.udpConn.SetReadDeadline(t)
}

// ReadPacket reads a single SOCKS5 UDP datagram into buf.
// When timeout > 0, it sets a read deadline before reading; when timeout <= 0,
// callers manage deadlines coarsely via SetReadDeadline to avoid per-packet churn.
func (c *socks5UDPConn) ReadPacket(buf []byte, timeout time.Duration) ([]byte, netip.AddrPort, error) {
	if timeout > 0 {
		_ = c.udpConn.SetReadDeadline(time.Now().Add(timeout))
	}
	n, err := c.udpConn.Read(buf)
	if err != nil {
		return nil, netip.AddrPort{}, err
	}
	return unpackSocks5UDPPacket(buf[:n])
}

// watchControl blocks reading from the SOCKS5 UDP ASSOCIATE TCP control stream
// and invokes onClose as soon as the server terminates the association (EOF/RST)
// or Close() is called locally.
func (c *socks5UDPConn) watchControl(onClose func()) {
	if c.tcpCtrl == nil {
		return
	}
	var b [1]byte
	for {
		_, err := c.tcpCtrl.Read(b[:])
		if err != nil {
			if onClose != nil {
				onClose()
			}
			return
		}
	}
}

func unpackSocks5UDPPacket(pkt []byte) ([]byte, netip.AddrPort, error) {
	if len(pkt) < 4 {
		return nil, netip.AddrPort{}, errors.New("socks5 udp packet too short")
	}
	if pkt[2] != 0x00 {
		return nil, netip.AddrPort{}, errors.New("socks5 fragmented udp packets not supported")
	}
	offset := 4
	var addr netip.Addr
	switch pkt[3] {
	case socks5AtypIPv4:
		if len(pkt) < offset+4+2 {
			return nil, netip.AddrPort{}, errors.New("socks5 udp ipv4 header truncated")
		}
		var a4 [4]byte
		copy(a4[:], pkt[offset:offset+4])
		addr = netip.AddrFrom4(a4)
		offset += 4
	case socks5AtypIPv6:
		if len(pkt) < offset+16+2 {
			return nil, netip.AddrPort{}, errors.New("socks5 udp ipv6 header truncated")
		}
		var a16 [16]byte
		copy(a16[:], pkt[offset:offset+16])
		addr = netip.AddrFrom16(a16)
		offset += 16
	case socks5AtypDomain:
		if len(pkt) < offset+1 {
			return nil, netip.AddrPort{}, errors.New("socks5 udp domain length truncated")
		}
		dlen := int(pkt[offset])
		offset++
		if len(pkt) < offset+dlen+2 {
			return nil, netip.AddrPort{}, errors.New("socks5 udp domain header truncated")
		}
		if parsed, err := netip.ParseAddr(string(pkt[offset : offset+dlen])); err == nil {
			addr = parsed
		}
		offset += dlen
	default:
		return nil, netip.AddrPort{}, fmt.Errorf("socks5 udp unknown atyp 0x%02x", pkt[3])
	}
	port := binary.BigEndian.Uint16(pkt[offset : offset+2])
	offset += 2

	var ap netip.AddrPort
	if addr.IsValid() {
		ap = netip.AddrPortFrom(addr, port)
	}
	return pkt[offset:], ap, nil
}

func (c *socks5UDPConn) Close() error {
	c.closeOnce.Do(func() {
		if c.udpConn != nil {
			_ = c.udpConn.Close()
		}
		if c.tcpCtrl != nil {
			_ = c.tcpCtrl.Close()
		}
	})
	return nil
}
