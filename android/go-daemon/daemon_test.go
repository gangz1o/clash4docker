package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/api"
	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/sagernet/gvisor/pkg/buffer"
	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/sagernet/gvisor/pkg/tcpip/checksum"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/gvisor/pkg/tcpip/link/channel"
	"github.com/sagernet/gvisor/pkg/tcpip/link/loopback"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv4"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/tcp"
)

func TestSocks5TCPDialAndAuth(t *testing.T) {
	// Start mock echo target server.
	echoLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoLn.Close()
	go func() {
		for {
			c, err := echoLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	// Start mock SOCKS5 server requiring username/password auth.
	socksLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socksLn.Close()

	go func() {
		for {
			c, err := socksLn.Accept()
			if err != nil {
				return
			}
			go handleMockSocks5TCP(c, "glash", "s3cr3t")
		}
	}()

	targetAP := netip.MustParseAddrPort(echoLn.Addr().String())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := dialSocks5TCP(ctx, socksLn.Addr().String(), "glash", "s3cr3t", targetAP.Addr(), targetAP.Port())
	if err != nil {
		t.Fatalf("dialSocks5TCP failed: %v", err)
	}
	defer conn.Close()

	msg := []byte("hello-glash-android")
	if _, err := conn.Write(msg); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(msg))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatalf("echo mismatch: got %q want %q", got, msg)
	}

	// Wrong credentials must fail.
	if badConn, err := dialSocks5TCP(ctx, socksLn.Addr().String(), "glash", "wrong", targetAP.Addr(), targetAP.Port()); err == nil {
		_ = badConn.Close()
		t.Fatal("expected auth failure with wrong password")
	}
}

func handleMockSocks5TCP(c net.Conn, wantUser, wantPass string) {
	defer c.Close()
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		return
	}
	methods := make([]byte, int(hdr[1]))
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	_, _ = c.Write([]byte{0x05, 0x02}) // Require user/pass

	var uHdr [2]byte
	if _, err := io.ReadFull(c, uHdr[:]); err != nil {
		return
	}
	user := make([]byte, int(uHdr[1]))
	if _, err := io.ReadFull(c, user); err != nil {
		return
	}
	var pLen [1]byte
	if _, err := io.ReadFull(c, pLen[:]); err != nil {
		return
	}
	pass := make([]byte, int(pLen[0]))
	if _, err := io.ReadFull(c, pass); err != nil {
		return
	}
	if string(user) != wantUser || string(pass) != wantPass {
		_, _ = c.Write([]byte{0x01, 0x01})
		return
	}
	_, _ = c.Write([]byte{0x01, 0x00})

	var reqHdr [4]byte
	if _, err := io.ReadFull(c, reqHdr[:]); err != nil {
		return
	}
	var ip4 [4]byte
	if _, err := io.ReadFull(c, ip4[:]); err != nil {
		return
	}
	var portBuf [2]byte
	if _, err := io.ReadFull(c, portBuf[:]); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portBuf[:])
	dst := netip.AddrPortFrom(netip.AddrFrom4(ip4), port).String()
	upstream, err := net.DialTimeout("tcp", dst, 3*time.Second)
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer upstream.Close()
	_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})
	go func() {
		_, _ = io.Copy(upstream, c)
	}()
	_, _ = io.Copy(c, upstream)
}

func TestSocks5UDPAssociateUnspecifiedBindAddr(t *testing.T) {
	// Mock UDP echo relay simulating Mihomo's SOCKS5 UDP relay (returning 0.0.0.0:<port>).
	udpRelay, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer udpRelay.Close()
	relayPort := uint16(udpRelay.LocalAddr().(*net.UDPAddr).Port)

	go func() {
		buf := make([]byte, 4096)
		for {
			n, clientAddr, err := udpRelay.ReadFromUDP(buf)
			if err != nil {
				return
			}
			// Echo the exact RFC 1928 SOCKS5 UDP packet back.
			_, _ = udpRelay.WriteToUDP(buf[:n], clientAddr)
		}
	}()

	socksLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socksLn.Close()

	go func() {
		c, err := socksLn.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		var g [3]byte
		_, _ = io.ReadFull(c, g[:])
		_, _ = c.Write([]byte{0x05, 0x00})
		var req [10]byte
		_, _ = io.ReadFull(c, req[:])
		// Reply with 0.0.0.0:<relayPort> (just like Mihomo does).
		reply := []byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, byte(relayPort >> 8), byte(relayPort)}
		_, _ = c.Write(reply)
		_, _ = io.Copy(io.Discard, c)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	udpConn, err := dialSocks5UDP(ctx, socksLn.Addr().String(), "", "")
	if err != nil {
		t.Fatalf("dialSocks5UDP failed: %v", err)
	}
	defer udpConn.Close()

	dstIP := netip.MustParseAddr("198.18.0.42")
	payload := []byte("quic-datagram-test")
	if err := udpConn.WritePacket(dstIP, 443, payload); err != nil {
		t.Fatalf("WritePacket failed: %v", err)
	}

	buf := make([]byte, 2048)
	gotPayload, gotAP, err := udpConn.ReadPacket(buf, 3*time.Second)
	if err != nil {
		t.Fatalf("ReadPacket failed: %v", err)
	}
	if !bytes.Equal(gotPayload, payload) {
		t.Fatalf("payload mismatch: got %q want %q", gotPayload, payload)
	}
	if gotAP.Addr() != dstIP || gotAP.Port() != 443 {
		t.Fatalf("unexpected source addr: %v", gotAP)
	}
}

func TestTunEngineDNSHijackEndToEnd(t *testing.T) {
	// Mock Mihomo local DNS UDP server.
	dnsSrv, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer dnsSrv.Close()

	mockDNSReply := []byte{0x12, 0x34, 0x81, 0x80, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 'o', 'k'}
	go func() {
		buf := make([]byte, 2048)
		n, addr, err := dnsSrv.ReadFromUDP(buf)
		if err != nil || n == 0 {
			return
		}
		_, _ = dnsSrv.WriteToUDP(mockDNSReply, addr)
	}()

	engine := newTunEngine(func() proxyEndpoint {
		return proxyEndpoint{Running: true, SocksAddr: "127.0.0.1:7892"}
	}, dnsSrv.LocalAddr().String())

	chEP := channel.New(64, 1500, "")
	if err := engine.AttachLinkEndpoint(chEP, 1500, false, dnsSrv.LocalAddr().String(), func() { chEP.Close() }); err != nil {
		t.Fatalf("AttachLinkEndpoint failed: %v", err)
	}
	defer engine.Detach()

	// Build a raw IPv4 + UDP DNS query packet: 172.19.0.1:54321 -> 172.19.0.2:53.
	dnsQuery := []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 'q'}
	rawPkt := buildIPv4UDPPacket(
		[4]byte{172, 19, 0, 1}, 54321,
		[4]byte{172, 19, 0, 2}, 53,
		dnsQuery,
	)

	pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
		Payload: buffer.MakeWithData(rawPkt),
	})
	chEP.InjectInbound(header.IPv4ProtocolNumber, pkt)
	pkt.DecRef()

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	replyPkt := chEP.ReadContext(ctx)
	if replyPkt == nil {
		t.Fatal("timed out waiting for hijacked DNS reply packet from gVisor TUN stack")
	}
	defer replyPkt.DecRef()

	replyBytes := replyPkt.ToView().AsSlice()
	ipHdr := header.IPv4(replyBytes)
	if ipHdr.SourceAddress() != tcpip.AddrFrom4([4]byte{172, 19, 0, 2}) {
		t.Fatalf("unexpected DNS reply src IP: %v", ipHdr.SourceAddress())
	}
	if ipHdr.DestinationAddress() != tcpip.AddrFrom4([4]byte{172, 19, 0, 1}) {
		t.Fatalf("unexpected DNS reply dst IP: %v", ipHdr.DestinationAddress())
	}
	udpHdr := header.UDP(ipHdr.Payload())
	if udpHdr.SourcePort() != 53 || udpHdr.DestinationPort() != 54321 {
		t.Fatalf("unexpected UDP ports: %d -> %d", udpHdr.SourcePort(), udpHdr.DestinationPort())
	}
	if !bytes.Equal(udpHdr.Payload(), mockDNSReply) {
		t.Fatalf("DNS reply payload mismatch: got %x want %x", udpHdr.Payload(), mockDNSReply)
	}

	st := engine.Stats()
	if !st.Attached || st.TotalDNS < 1 || st.BytesTx == 0 || st.BytesRx == 0 {
		t.Fatalf("unexpected tun stats: %+v", st)
	}
}

func buildIPv4UDPPacket(srcIP [4]byte, srcPort uint16, dstIP [4]byte, dstPort uint16, payload []byte) []byte {
	totalLen := header.IPv4MinimumSize + header.UDPMinimumSize + len(payload)
	buf := make([]byte, totalLen)
	ip := header.IPv4(buf)
	ip.Encode(&header.IPv4Fields{
		TotalLength: uint16(totalLen),
		TTL:         64,
		Protocol:    uint8(header.UDPProtocolNumber),
		SrcAddr:     tcpip.AddrFrom4(srcIP),
		DstAddr:     tcpip.AddrFrom4(dstIP),
	})
	ip.SetChecksum(^ip.CalculateChecksum())

	u := header.UDP(buf[header.IPv4MinimumSize:])
	u.Encode(&header.UDPFields{
		SrcPort: srcPort,
		DstPort: dstPort,
		Length:  uint16(header.UDPMinimumSize + len(payload)),
	})
	copy(buf[header.IPv4MinimumSize+header.UDPMinimumSize:], payload)
	xsum := header.PseudoHeaderChecksum(header.UDPProtocolNumber, tcpip.AddrFrom4(srcIP), tcpip.AddrFrom4(dstIP), uint16(header.UDPMinimumSize+len(payload)))
	xsum = checksum.Checksum(payload, xsum)
	u.SetChecksum(^u.CalculateChecksum(xsum))
	return buf
}

func TestTunIPCCommands(t *testing.T) {
	// Keep Unix socket path short for macOS 104-char sockaddr_un limit.
	tmpDir, err := os.MkdirTemp("/tmp", "glash-ipc-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)
	sockPath := filepath.Join(tmpDir, "tun.sock")

	engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
	srv, err := startTunIPCServer(sockPath, engine, tunIPCHooks{})
	if err != nil {
		t.Fatalf("startTunIPCServer failed: %v", err)
	}
	defer srv.Close()

	sendCmd := func(cmd string) string {
		c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sockPath, Net: "unix"})
		if err != nil {
			t.Fatalf("dial unix: %v", err)
		}
		defer c.Close()
		_, _ = c.Write([]byte(cmd))
		resp, err := io.ReadAll(c)
		if err != nil {
			t.Fatalf("read response: %v", err)
		}
		return strings.TrimSpace(string(resp))
	}

	if got := sendCmd("PING\n"); got != "PONG" {
		t.Fatalf("PING got %q want PONG", got)
	}
	if got := sendCmd("ATTACH 1500 0\n"); !strings.HasPrefix(got, "ERR") {
		t.Fatalf("ATTACH without fd should error, got %q", got)
	}
	if got := sendCmd("DETACH\n"); got != "OK" {
		t.Fatalf("DETACH got %q want OK", got)
	}
	statusRaw := sendCmd("STATUS\n")
	var st tunStats
	if err := json.Unmarshal([]byte(statusRaw), &st); err != nil {
		t.Fatalf("STATUS invalid JSON %q: %v", statusRaw, err)
	}
	if st.Attached {
		t.Fatal("expected attached=false after DETACH")
	}
}

func TestAndroidHTTPBootAndInfo(t *testing.T) {
	tmpDir := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir:        filepath.Join(tmpDir, "config"),
		GeodataDir:       filepath.Join(tmpDir, "geodata"),
		HooksDir:         filepath.Join(tmpDir, "hooks.d"),
		MihomoBin:        filepath.Join(tmpDir, "missing-mihomo"),
		PIDFile:          filepath.Join(tmpDir, "mihomo.pid"),
		InternalCtl:      pickFreeLoopbackAddr("127.0.0.1:0"),
		OpenWrtProxyMode: "tproxy",
		EnsureDNSListen:  "127.0.0.1:1053",
	}, "3.8.0-android-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.Shutdown()

	tun := newTunEngine(func() proxyEndpoint { return resolveLiveProxyEndpoint(svc) }, "127.0.0.1:1053")
	srv := newAndroidHTTPServer(svc, api.NewServer(svc).Handler(), "", "nonce-test-123", "/fake/libmihomo.so", filepath.Join(tmpDir, "config"), "127.0.0.1:1053", tun)
	defer srv.Close()

	// Bad nonce must be rejected.
	badReq := httptest.NewRequest(http.MethodGet, "/android/boot?nonce=wrong", nil)
	badReq.RemoteAddr = "127.0.0.1:12345"
	badRec := httptest.NewRecorder()
	srv.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for bad nonce, got %d", badRec.Code)
	}

	// Valid nonce redirects to /.
	okReq := httptest.NewRequest(http.MethodGet, "/android/boot?nonce=nonce-test-123", nil)
	okReq.RemoteAddr = "127.0.0.1:12345"
	okRec := httptest.NewRecorder()
	srv.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusFound || okRec.Header().Get("Location") != "/" {
		t.Fatalf("expected 302 -> /, got %d (%s)", okRec.Code, okRec.Header().Get("Location"))
	}

	// /android/info returns structured metadata.
	infoReq := httptest.NewRequest(http.MethodGet, "/android/info", nil)
	infoReq.RemoteAddr = "127.0.0.1:12345"
	infoRec := httptest.NewRecorder()
	srv.ServeHTTP(infoRec, infoReq)
	if infoRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /android/info, got %d", infoRec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(infoRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid info json: %v", err)
	}
	if payload["android"] != true || payload["dnsListen"] != "127.0.0.1:1053" {
		t.Fatalf("unexpected info payload: %+v", payload)
	}
}

func TestTunForwardRelayTCPAndPools(t *testing.T) {
	// Verify virtual VPN DNS matching (including IPv4-mapped IPv6).
	if !isVirtualVpnDNS(netip.MustParseAddr("198.19.0.2")) ||
		!isVirtualVpnDNS(netip.MustParseAddr("::ffff:198.19.0.2")) ||
		!isVirtualVpnDNS(netip.MustParseAddr("fdfe:dcba:9876::2")) ||
		isVirtualVpnDNS(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("isVirtualVpnDNS returned unexpected result")
	}

	// Verify pool buffer sizes and concurrent Get/Put safety under -race.
	var poolWG sync.WaitGroup
	for range 8 {
		poolWG.Add(1)
		go func() {
			defer poolWG.Done()
			tcpBuf := tcpCopyBufPool.Get().(*[tunTCPCopyBufSize]byte)
			if len(tcpBuf) != 16*1024 {
				t.Errorf("unexpected tcpCopyBufPool size: %d", len(tcpBuf))
			}
			tcpBuf[0] = 1
			tcpCopyBufPool.Put(tcpBuf)

			udpSmall, relSmall := acquireUDPPayloadBuf(1500 + 64)
			if len(udpSmall) != tunUDPSmallBufSize {
				t.Errorf("unexpected small udp buf size: %d", len(udpSmall))
			}
			udpSmall[0] = 2
			relSmall()

			udpMed, relMed := acquireUDPPayloadBuf(9000 + 64)
			if len(udpMed) != tunUDPMediumBufSize {
				t.Errorf("unexpected medium udp buf size: %d", len(udpMed))
			}
			udpMed[0] = 4
			relMed()

			udpLarge, relLarge := acquireUDPPayloadBuf(32000)
			if len(udpLarge) != socks5UDPLargeBufSize {
				t.Errorf("unexpected large udp buf size: %d", len(udpLarge))
			}
			udpLarge[0] = 5
			relLarge()

			dnsBuf := dnsUDPBufPool.Get().(*[tunDNSUDPBufSize]byte)
			if len(dnsBuf) != 4096 {
				t.Errorf("unexpected dnsUDPBufPool size: %d", len(dnsBuf))
			}
			dnsBuf[0] = 3
			dnsUDPBufPool.Put(dnsBuf)
		}()
	}
	poolWG.Wait()

	// Exercise relayTCP end-to-end with real *gonet.TCPConn and *net.TCPConn
	// across multiple 32KB buffer cycles concurrently.
	echoLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoLn.Close()
	go func() {
		for {
			c, err := echoLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol},
	})
	defer func() {
		s.Close()
		s.Wait()
	}()
	const nicID = tcpip.NICID(1)
	if tcErr := s.CreateNIC(nicID, loopback.New()); tcErr != nil {
		t.Fatalf("CreateNIC: %v", tcErr)
	}
	loopAddr := tcpip.AddrFrom4([4]byte{127, 0, 0, 1})
	if tcErr := s.AddProtocolAddress(nicID, tcpip.ProtocolAddress{
		Protocol:          ipv4.ProtocolNumber,
		AddressWithPrefix: loopAddr.WithPrefix(),
	}, stack.AddressProperties{}); tcErr != nil {
		t.Fatalf("AddProtocolAddress: %v", tcErr)
	}
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: nicID}})

	gLn, err := gonet.ListenTCP(s, tcpip.FullAddress{NIC: nicID, Addr: loopAddr, Port: 18080}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatalf("gonet.ListenTCP: %v", err)
	}
	defer gLn.Close()

	engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const (
		conns   = 4
		paySize = 80 * 1024 // > 2x 32KB pooled buffer
	)
	payload := bytes.Repeat([]byte("glash-tun-pool-check-0123456789!"), paySize/32)

	var srvWG sync.WaitGroup
	srvWG.Add(conns)
	go func() {
		for range conns {
			c, err := gLn.Accept()
			if err != nil {
				return
			}
			go func(client *gonet.TCPConn) {
				defer srvWG.Done()
				upstream, err := net.DialTimeout("tcp", echoLn.Addr().String(), 3*time.Second)
				if err != nil {
					_ = client.Close()
					t.Errorf("dial echo upstream: %v", err)
					return
				}
				engine.relayTCP(ctx, client, upstream)
			}(c.(*gonet.TCPConn))
		}
	}()

	var cliWG sync.WaitGroup
	for range conns {
		cliWG.Add(1)
		go func() {
			defer cliWG.Done()
			cli, err := gonet.DialTCP(s, tcpip.FullAddress{NIC: nicID, Addr: loopAddr, Port: 18080}, ipv4.ProtocolNumber)
			if err != nil {
				t.Errorf("gonet.DialTCP: %v", err)
				return
			}
			defer cli.Close()

			writeDone := make(chan error, 1)
			go func() {
				_, wErr := cli.Write(payload)
				_ = cli.CloseWrite()
				writeDone <- wErr
			}()
			got, rErr := io.ReadAll(cli)
			if wErr := <-writeDone; wErr != nil {
				t.Errorf("client write: %v", wErr)
				return
			}
			if rErr != nil {
				t.Errorf("client read: %v", rErr)
				return
			}
			if !bytes.Equal(got, payload) {
				t.Errorf("relayTCP payload mismatch: got %d bytes want %d", len(got), len(payload))
			}
		}()
	}
	cliWG.Wait()
	srvWG.Wait()

	wantTotal := int64(conns * len(payload))
	st := engine.Stats()
	if st.BytesTx != wantTotal || st.BytesRx != wantTotal {
		t.Fatalf("unexpected relayTCP byte counters: tx=%d rx=%d want=%d", st.BytesTx, st.BytesRx, wantTotal)
	}
}

func TestTunEngineAttachFDOwnershipNoDoubleClose(t *testing.T) {
	t.Run("linkEndpointErrorClosesOnce", func(t *testing.T) {
		var closes atomic.Int32
		engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
		engine.newLinkEP = func(int, uint32) (stack.LinkEndpoint, func(), error) {
			return nil, nil, errors.New("boom")
		}
		engine.closeFD = func(int) error {
			closes.Add(1)
			return nil
		}
		if err := engine.Attach(42, 1500, false, ""); err == nil {
			t.Fatal("expected error from Attach")
		}
		if got := closes.Load(); got != 1 {
			t.Fatalf("expected closeFD count=1, got %d", got)
		}
	})

	t.Run("attachLinkEndpointErrorClosesOnce", func(t *testing.T) {
		var closes, cleanups atomic.Int32
		engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
		engine.newLinkEP = func(int, uint32) (stack.LinkEndpoint, func(), error) {
			// Returning nil linkEP forces AttachLinkEndpoint to fail after newLinkEP succeeds.
			return nil, func() { cleanups.Add(1) }, nil
		}
		engine.closeFD = func(int) error {
			closes.Add(1)
			return nil
		}
		if err := engine.Attach(42, 1500, false, ""); err == nil {
			t.Fatal("expected error from AttachLinkEndpoint")
		}
		if cleanups.Load() != 1 || closes.Load() != 1 {
			t.Fatalf("expected cleanup=1 closeFD=1, got cleanup=%d closeFD=%d", cleanups.Load(), closes.Load())
		}
	})

	t.Run("detachTwiceClosesOnce", func(t *testing.T) {
		var closes, cleanups atomic.Int32
		engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
		engine.newLinkEP = func(_ int, mtu uint32) (stack.LinkEndpoint, func(), error) {
			ep := channel.New(16, mtu, "")
			return ep, func() {
				cleanups.Add(1)
				ep.Close()
			}, nil
		}
		engine.closeFD = func(int) error {
			closes.Add(1)
			return nil
		}
		if err := engine.Attach(42, 1500, false, ""); err != nil {
			t.Fatalf("Attach failed: %v", err)
		}
		if closes.Load() != 0 {
			t.Fatalf("FD must stay open while attached, got closes=%d", closes.Load())
		}
		engine.Detach()
		engine.Detach()
		if cleanups.Load() != 1 || closes.Load() != 1 {
			t.Fatalf("expected cleanup=1 closeFD=1 after double Detach, got cleanup=%d closeFD=%d", cleanups.Load(), closes.Load())
		}
	})

	t.Run("ipcAttachErrorDoesNotDoubleCloseOSFD", func(t *testing.T) {
		tmpDir, err := os.MkdirTemp("/tmp", "glash-fd-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(tmpDir)
		sockPath := filepath.Join(tmpDir, "tun.sock")

		var (
			closes   atomic.Int32
			closeErr atomic.Value
			canaryMu sync.Mutex
			canaryFD = -1
		)
		engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
		engine.newLinkEP = func(int, uint32) (stack.LinkEndpoint, func(), error) {
			return nil, func() {}, nil // triggers AttachLinkEndpoint error
		}
		engine.closeFD = func(fd int) error {
			closes.Add(1)
			err := syscall.Close(fd)
			if err != nil {
				closeErr.Store(err)
			}
			// Reclaim the lowest free FD slot (usually fd itself) as a canary: if tun_ipc
			// erroneously called syscall.Close(tunFd) again, this canary FD would be closed.
			if dupFD, dErr := syscall.Dup(0); dErr == nil {
				canaryMu.Lock()
				canaryFD = dupFD
				canaryMu.Unlock()
			}
			return err
		}
		defer func() {
			canaryMu.Lock()
			fd := canaryFD
			canaryFD = -1
			canaryMu.Unlock()
			if fd >= 0 {
				_ = syscall.Close(fd)
			}
		}()

		srv, err := startTunIPCServer(sockPath, engine, tunIPCHooks{})
		if err != nil {
			t.Fatalf("startTunIPCServer: %v", err)
		}
		defer srv.Close()

		pr, pw, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer pr.Close()
		defer pw.Close()

		c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sockPath, Net: "unix"})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()

		oob := syscall.UnixRights(int(pr.Fd()))
		if _, _, err := c.WriteMsgUnix([]byte("ATTACH 1500 0\n"), oob, nil); err != nil {
			t.Fatalf("WriteMsgUnix: %v", err)
		}
		resp, err := io.ReadAll(c)
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
		if !strings.HasPrefix(strings.TrimSpace(string(resp)), "ERR ") {
			t.Fatalf("expected ERR response, got %q", string(resp))
		}
		if got := closes.Load(); got != 1 {
			t.Fatalf("expected closeFD count=1, got %d", got)
		}
		if v := closeErr.Load(); v != nil {
			t.Fatalf("syscall.Close failed inside closeFD: %v", v)
		}
		canaryMu.Lock()
		cfd := canaryFD
		canaryMu.Unlock()
		if cfd >= 0 {
			var st syscall.Stat_t
			if err := syscall.Fstat(cfd, &st); err != nil {
				t.Fatalf("canary FD %d was unexpectedly closed (double-close detected): %v", cfd, err)
			}
		}
	})
}

func TestSocks5UDPWritePacketPooled(t *testing.T) {
	relayLn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer relayLn.Close()

	udpConn, err := net.DialUDP("udp4", nil, relayLn.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	s5 := &socks5UDPConn{udpConn: udpConn}
	defer s5.Close()

	cases := []struct {
		name    string
		dstIP   netip.Addr
		dstPort uint16
		payload []byte
	}{
		{
			name:    "smallIPv4QUIC",
			dstIP:   netip.MustParseAddr("198.18.0.10"),
			dstPort: 443,
			payload: bytes.Repeat([]byte("q"), 1200),
		},
		{
			name:    "largeIPv6Jumbo",
			dstIP:   netip.MustParseAddr("2001:db8::42"),
			dstPort: 51820,
			payload: bytes.Repeat([]byte("j"), 4096),
		},
	}

	readBuf := make([]byte, maxSocks5UDPPayload)
	for _, tc := range cases {
		if err := s5.WritePacket(tc.dstIP, tc.dstPort, tc.payload); err != nil {
			t.Fatalf("%s WritePacket failed: %v", tc.name, err)
		}
		_ = relayLn.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, err := relayLn.ReadFromUDP(readBuf)
		if err != nil {
			t.Fatalf("%s ReadFromUDP failed: %v", tc.name, err)
		}
		gotPayload, gotAP, err := unpackSocks5UDPPacket(readBuf[:n])
		if err != nil {
			t.Fatalf("%s unpack failed: %v", tc.name, err)
		}
		if gotAP.Addr() != tc.dstIP || gotAP.Port() != tc.dstPort {
			t.Fatalf("%s addr mismatch: got %v want %v:%d", tc.name, gotAP, tc.dstIP, tc.dstPort)
		}
		if !bytes.Equal(gotPayload, tc.payload) {
			t.Fatalf("%s payload mismatch: got %d bytes want %d", tc.name, len(gotPayload), len(tc.payload))
		}
	}

	// Concurrent WritePacket calls across both pools under -race.
	doneDrain := make(chan struct{})
	go func() {
		defer close(doneDrain)
		buf := make([]byte, 8192)
		for {
			_ = relayLn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			if _, _, err := relayLn.ReadFromUDP(buf); err != nil {
				return
			}
		}
	}()
	var wg sync.WaitGroup
	smallPay := bytes.Repeat([]byte("s"), 1200)
	largePay := bytes.Repeat([]byte("l"), 4096)
	dst := netip.MustParseAddr("198.18.0.99")
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 16 {
				if err := s5.WritePacket(dst, 443, smallPay); err != nil {
					t.Errorf("concurrent small WritePacket: %v", err)
					return
				}
				if err := s5.WritePacket(dst, 443, largePay); err != nil {
					t.Errorf("concurrent large WritePacket: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	<-doneDrain
}

func BenchmarkSocks5UDPWritePacket(b *testing.B) {
	relayLn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		b.Fatal(err)
	}
	defer relayLn.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			if _, _, err := relayLn.ReadFromUDPAddrPort(buf); err != nil {
				return
			}
		}
	}()

	udpConn, err := net.DialUDP("udp4", nil, relayLn.LocalAddr().(*net.UDPAddr))
	if err != nil {
		b.Fatal(err)
	}
	s5 := &socks5UDPConn{udpConn: udpConn}
	defer s5.Close()

	dst := netip.MustParseAddr("198.18.0.10")
	payload := make([]byte, 1200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := s5.WritePacket(dst, 443, payload); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRelayTCPHalfCloseDeadPeerAndBufferedCloseWrite(t *testing.T) {
	origTimeout := tunTCPHalfCloseTimeout
	tunTCPHalfCloseTimeout = 120 * time.Millisecond
	defer func() { tunTCPHalfCloseTimeout = origTimeout }()

	// 1. Verify bufferedConn.CloseWrite propagates FIN to underlying TCPConn.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	eofCh := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			eofCh <- err
			return
		}
		defer c.Close()
		_, rErr := io.ReadAll(c)
		eofCh <- rErr
	}()
	rawC, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	bc := &bufferedConn{Conn: rawC, br: nil}
	if err := bc.CloseWrite(); err != nil {
		t.Fatalf("bufferedConn.CloseWrite failed: %v", err)
	}
	select {
	case rErr := <-eofCh:
		if rErr != nil {
			t.Fatalf("peer ReadAll error after CloseWrite: %v", rErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("peer did not observe EOF after bufferedConn.CloseWrite")
	}
	_ = bc.Close()

	// 2. Verify relayTCP does not leak goroutines when upstream closes write
	// while mobile client (gonet.TCPConn) stays silent/frozen without sending FIN.
	deadSrv, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer deadSrv.Close()
	go func() {
		c, err := deadSrv.Accept()
		if err != nil {
			return
		}
		_, _ = c.Write([]byte("bye"))
		_ = c.Close() // server immediately closes, sending FIN to upstream reader
	}()

	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol},
	})
	defer s.Destroy()
	const nicID = tcpip.NICID(1)
	if tcErr := s.CreateNIC(nicID, loopback.New()); tcErr != nil {
		t.Fatalf("CreateNIC: %v", tcErr)
	}
	loopAddr := tcpip.AddrFrom4([4]byte{127, 0, 0, 1})
	if tcErr := s.AddProtocolAddress(nicID, tcpip.ProtocolAddress{
		Protocol:          ipv4.ProtocolNumber,
		AddressWithPrefix: loopAddr.WithPrefix(),
	}, stack.AddressProperties{}); tcErr != nil {
		t.Fatalf("AddProtocolAddress: %v", tcErr)
	}
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: nicID}})

	gLn, err := gonet.ListenTCP(s, tcpip.FullAddress{NIC: nicID, Addr: loopAddr, Port: 18081}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatalf("gonet.ListenTCP: %v", err)
	}
	defer gLn.Close()

	engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	baseGoroutines := runtime.NumGoroutine()
	relayDone := make(chan time.Duration, 1)
	go func() {
		c, err := gLn.Accept()
		if err != nil {
			return
		}
		upstream, err := net.DialTimeout("tcp", deadSrv.Addr().String(), 2*time.Second)
		if err != nil {
			_ = c.Close()
			return
		}
		start := time.Now()
		engine.relayTCP(ctx, c.(*gonet.TCPConn), upstream)
		relayDone <- time.Since(start)
	}()

	// Frozen mobile client reads "bye" + FIN, then deliberately NEVER closes its write half.
	cli, err := gonet.DialTCP(s, tcpip.FullAddress{NIC: nicID, Addr: loopAddr, Port: 18081}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatalf("gonet.DialTCP: %v", err)
	}
	defer cli.Close()
	got, err := io.ReadAll(cli)
	if err != nil || string(got) != "bye" {
		t.Fatalf("frozen client read got %q err=%v", string(got), err)
	}

	select {
	case dur := <-relayDone:
		if dur > 2*time.Second {
			t.Fatalf("relayTCP took too long to drain half-closed dead peer: %v", dur)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("relayTCP leaked / wedged indefinitely on half-closed dead peer")
	}

	// Ensure no leaked relay goroutines remain.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baseGoroutines+2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if cur := runtime.NumGoroutine(); cur > baseGoroutines+4 {
		t.Fatalf("possible goroutine leak after half-close teardown: before=%d after=%d", baseGoroutines, cur)
	}
}

func startMockSocks5UDPRelay(t *testing.T, onCtrl func(ctrl net.Conn)) (socksAddr string, closeAll func()) {
	t.Helper()
	udpRelay, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	relayPort := uint16(udpRelay.LocalAddr().(*net.UDPAddr).Port)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, clientAddr, err := udpRelay.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = udpRelay.WriteToUDP(buf[:n], clientAddr)
		}
	}()

	socksLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = udpRelay.Close()
		t.Fatal(err)
	}
	var ctrlsMu sync.Mutex
	var ctrls []net.Conn
	go func() {
		for {
			c, err := socksLn.Accept()
			if err != nil {
				return
			}
			ctrlsMu.Lock()
			ctrls = append(ctrls, c)
			ctrlsMu.Unlock()
			go func(conn net.Conn) {
				defer conn.Close()
				var g [3]byte
				if _, err := io.ReadFull(conn, g[:]); err != nil {
					return
				}
				_, _ = conn.Write([]byte{0x05, 0x00})
				var req [10]byte
				if _, err := io.ReadFull(conn, req[:]); err != nil {
					return
				}
				reply := []byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, byte(relayPort >> 8), byte(relayPort)}
				_, _ = conn.Write(reply)
				if onCtrl != nil {
					onCtrl(conn)
					return
				}
				_, _ = io.Copy(io.Discard, conn)
			}(c)
		}
	}()

	return socksLn.Addr().String(), func() {
		_ = socksLn.Close()
		_ = udpRelay.Close()
		ctrlsMu.Lock()
		for _, c := range ctrls {
			_ = c.Close()
		}
		ctrlsMu.Unlock()
	}
}

func TestUDPNatBurstCtrlEOFAndCapEviction(t *testing.T) {
	t.Run("burstPacketsAndCtrlEOFTeardown", func(t *testing.T) {
		ctrlCh := make(chan net.Conn, 4)
		socksAddr, stopMock := startMockSocks5UDPRelay(t, func(c net.Conn) {
			ctrlCh <- c
			_, _ = io.Copy(io.Discard, c)
		})
		defer stopMock()

		engine := newTunEngine(func() proxyEndpoint {
			return proxyEndpoint{Running: true, SocksAddr: socksAddr}
		}, "127.0.0.1:1053")

		chEP := channel.New(64, 1500, "")
		if err := engine.AttachLinkEndpoint(chEP, 1500, false, "127.0.0.1:1053", func() { chEP.Close() }); err != nil {
			t.Fatalf("AttachLinkEndpoint: %v", err)
		}
		defer engine.Detach()

		// Inject a 3-packet burst immediately (before SOCKS5 UDP handshake finishes)
		// to verify zero burst drops and no udp.Forwarder race.
		want := []string{"quic-1", "quic-2", "quic-3"}
		for _, msg := range want {
			raw := buildIPv4UDPPacket([4]byte{172, 19, 0, 1}, 40001, [4]byte{1, 1, 1, 1}, 443, []byte(msg))
			pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(raw)})
			chEP.InjectInbound(header.IPv4ProtocolNumber, pkt)
			pkt.DecRef()
		}

		gotSet := make(map[string]bool)
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		for range len(want) {
			reply := chEP.ReadContext(ctx)
			if reply == nil {
				t.Fatalf("timed out waiting for burst UDP echo; got=%v", gotSet)
			}
			raw := reply.ToView().AsSlice()
			reply.DecRef()
			udpHdr := header.UDP(header.IPv4(raw).Payload())
			gotSet[string(udpHdr.Payload())] = true
		}
		for _, msg := range want {
			if !gotSet[msg] {
				t.Fatalf("missing burst UDP packet %q in %v", msg, gotSet)
			}
		}

		// Close SOCKS5 TCP control socket from server side -> session must tear down promptly
		// without waiting for the 60s idle timeout.
		select {
		case ctrl := <-ctrlCh:
			_ = ctrl.Close()
		case <-time.After(2 * time.Second):
			t.Fatal("did not observe SOCKS5 UDP control connection")
		}

		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if engine.Stats().ActiveUDP == 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if got := engine.Stats().ActiveUDP; got != 0 {
			t.Fatalf("expected activeUDP=0 immediately after tcpCtrl EOF, got %d", got)
		}
	})

	t.Run("boundedCapLRUEvictionAndIdleTrim", func(t *testing.T) {
		socksAddr, stopMock := startMockSocks5UDPRelay(t, nil)
		defer stopMock()

		engine := newTunEngine(func() proxyEndpoint {
			return proxyEndpoint{Running: true, SocksAddr: socksAddr}
		}, "127.0.0.1:1053")
		engine.maxUDPSessions = 3
		engine.udpIdleTimeout = 5 * time.Second

		chEP := channel.New(64, 1500, "")
		if err := engine.AttachLinkEndpoint(chEP, 1500, false, "127.0.0.1:1053", func() { chEP.Close() }); err != nil {
			t.Fatalf("AttachLinkEndpoint: %v", err)
		}
		defer engine.Detach()

		// Open 5 distinct client source ports -> cap=3 must evict 2 oldest LRU sessions.
		for i := range 5 {
			raw := buildIPv4UDPPacket([4]byte{172, 19, 0, 1}, uint16(50000+i), [4]byte{8, 8, 8, 8}, 443, []byte("ping"))
			pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(raw)})
			chEP.InjectInbound(header.IPv4ProtocolNumber, pkt)
			pkt.DecRef()
			time.Sleep(25 * time.Millisecond)
		}

		// Wait until at least 3 echoes have completed and activeUDP is strictly within cap=3.
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			st := engine.Stats()
			if st.ActiveUDP <= 3 && st.BytesRx >= 12 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if got := engine.Stats().ActiveUDP; got > 3 {
			t.Fatalf("expected activeUDP <= cap(3), got %d", got)
		}
		if engine.Stats().TotalUDP != 5 {
			t.Fatalf("expected totalUDP=5, got %d", engine.Stats().TotalUDP)
		}

		// Wait well past 30ms idle after echoes settle, then TrimIdleUDP must evict all idle sessions.
		time.Sleep(120 * time.Millisecond)
		evicted := engine.TrimIdleUDP(30 * time.Millisecond)
		if evicted == 0 {
			t.Fatal("expected TrimIdleUDP to evict idle sessions")
		}
		deadline = time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if engine.Stats().ActiveUDP == 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if got := engine.Stats().ActiveUDP; got != 0 {
			t.Fatalf("expected activeUDP=0 after TrimIdleUDP, got %d", got)
		}
	})

	t.Run("coarseIdleTimeoutWithoutPerPacketChurn", func(t *testing.T) {
		socksAddr, stopMock := startMockSocks5UDPRelay(t, nil)
		defer stopMock()

		engine := newTunEngine(func() proxyEndpoint {
			return proxyEndpoint{Running: true, SocksAddr: socksAddr}
		}, "127.0.0.1:1053")
		engine.udpIdleTimeout = 120 * time.Millisecond

		chEP := channel.New(32, 1500, "")
		if err := engine.AttachLinkEndpoint(chEP, 1500, false, "127.0.0.1:1053", func() { chEP.Close() }); err != nil {
			t.Fatalf("AttachLinkEndpoint: %v", err)
		}
		defer engine.Detach()

		raw := buildIPv4UDPPacket([4]byte{172, 19, 0, 1}, 51234, [4]byte{1, 1, 1, 1}, 443, []byte("idle-check"))
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(raw)})
		chEP.InjectInbound(header.IPv4ProtocolNumber, pkt)
		pkt.DecRef()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		reply := chEP.ReadContext(ctx)
		if reply == nil {
			t.Fatal("timed out waiting for UDP echo")
		}
		reply.DecRef()

		// Session must automatically expire after udpIdleTimeout (120ms).
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if engine.Stats().ActiveUDP == 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if got := engine.Stats().ActiveUDP; got != 0 {
			t.Fatalf("expected UDP session to expire after idle timeout, got activeUDP=%d", got)
		}
	})

	t.Run("dnsUDPQuickCloseNoLinger", func(t *testing.T) {
		dnsSrv, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
		if err != nil {
			t.Fatal(err)
		}
		defer dnsSrv.Close()
		go func() {
			buf := make([]byte, 512)
			n, addr, err := dnsSrv.ReadFromUDP(buf)
			if err == nil && n > 0 {
				_, _ = dnsSrv.WriteToUDP([]byte{0xab, 0xcd, 0x81, 0x80, 0, 1, 0, 1, 0, 0, 0, 0, 'o', 'k'}, addr)
			}
		}()

		engine := newTunEngine(func() proxyEndpoint {
			return proxyEndpoint{Running: true, SocksAddr: "127.0.0.1:7892"}
		}, dnsSrv.LocalAddr().String())
		chEP := channel.New(32, 1500, "")
		if err := engine.AttachLinkEndpoint(chEP, 1500, false, dnsSrv.LocalAddr().String(), func() { chEP.Close() }); err != nil {
			t.Fatalf("AttachLinkEndpoint: %v", err)
		}
		defer engine.Detach()

		raw := buildIPv4UDPPacket([4]byte{172, 19, 0, 1}, 55555, [4]byte{198, 19, 0, 2}, 53, []byte{0xab, 0xcd, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0, 'q'})
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(raw)})
		chEP.InjectInbound(header.IPv4ProtocolNumber, pkt)
		pkt.DecRef()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		reply := chEP.ReadContext(ctx)
		if reply == nil {
			t.Fatal("timed out waiting for DNS reply")
		}
		reply.DecRef()

		// Must exit immediately (<< 15s) after forwarding the reply.
		deadline := time.Now().Add(500 * time.Millisecond)
		for time.Now().Before(deadline) {
			if engine.Stats().ActiveUDP == 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if got := engine.Stats().ActiveUDP; got != 0 {
			t.Fatalf("DNS UDP goroutine lingered after reply: activeUDP=%d", got)
		}
	})
}

func TestTunIPCLifecycleCommands(t *testing.T) {
	tmpDir, err := os.MkdirTemp("/tmp", "glash-ipc2-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)
	sockPath := filepath.Join(tmpDir, "tun.sock")

	var (
		trimCount     atomic.Int32
		shutdownCount atomic.Int32
		screenMu      sync.Mutex
		screenEvents  []bool
	)

	engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
	srv, err := startTunIPCServer(sockPath, engine, tunIPCHooks{
		OnTrim: func() { trimCount.Add(1) },
		OnScreenState: func(interactive bool) {
			screenMu.Lock()
			screenEvents = append(screenEvents, interactive)
			screenMu.Unlock()
		},
		OnShutdown: func() { shutdownCount.Add(1) },
	})
	if err != nil {
		t.Fatalf("startTunIPCServer: %v", err)
	}
	defer srv.Close()

	sendCmd := func(cmd string) string {
		c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sockPath, Net: "unix"})
		if err != nil {
			t.Fatalf("dial unix: %v", err)
		}
		defer c.Close()
		_, _ = c.Write([]byte(cmd))
		resp, err := io.ReadAll(c)
		if err != nil {
			t.Fatalf("read response: %v", err)
		}
		return strings.TrimSpace(string(resp))
	}

	if got := sendCmd("TRIM\n"); got != "OK" {
		t.Fatalf("TRIM got %q want OK", got)
	}
	if trimCount.Load() != 1 {
		t.Fatalf("expected trimCount=1, got %d", trimCount.Load())
	}

	if got := sendCmd("SCREEN_STATE 0\n"); got != "OK" {
		t.Fatalf("SCREEN_STATE 0 got %q want OK", got)
	}
	if got := sendCmd("SCREEN_STATE 1\n"); got != "OK" {
		t.Fatalf("SCREEN_STATE 1 got %q want OK", got)
	}
	if got := sendCmd("SCREEN_STATE bogus\n"); !strings.HasPrefix(got, "ERR") {
		t.Fatalf("SCREEN_STATE bogus should fail, got %q", got)
	}
	if got := sendCmd("SCREEN_STATE\n"); !strings.HasPrefix(got, "ERR") {
		t.Fatalf("SCREEN_STATE missing arg should fail, got %q", got)
	}

	screenMu.Lock()
	if len(screenEvents) != 2 || screenEvents[0] != false || screenEvents[1] != true {
		t.Fatalf("unexpected screenEvents: %v", screenEvents)
	}
	screenMu.Unlock()

	if got := sendCmd("SHUTDOWN\n"); got != "OK" {
		t.Fatalf("SHUTDOWN got %q want OK", got)
	}
	if shutdownCount.Load() != 1 {
		t.Fatalf("expected shutdownCount=1, got %d", shutdownCount.Load())
	}
}

func TestTunEngineConcurrentAttachDetachZeroFDLeak(t *testing.T) {
	var (
		mu       sync.Mutex
		closedFD = make(map[int]int)
	)
	engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")
	engine.newLinkEP = func(_ int, mtu uint32) (stack.LinkEndpoint, func(), error) {
		ep := channel.New(8, mtu, "")
		return ep, func() { ep.Close() }, nil
	}
	engine.closeFD = func(fd int) error {
		mu.Lock()
		closedFD[fd]++
		mu.Unlock()
		return nil
	}

	const totalFDs = 16
	var wg sync.WaitGroup
	for i := range totalFDs {
		fd := 1000 + i
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := engine.Attach(fd, 1500, false, "127.0.0.1:1053"); err != nil {
				t.Errorf("Attach(%d) failed: %v", fd, err)
			}
			if fd%3 == 0 {
				engine.Detach()
			}
		}()
	}
	wg.Wait()
	engine.Detach()

	mu.Lock()
	defer mu.Unlock()
	for i := range totalFDs {
		fd := 1000 + i
		if got := closedFD[fd]; got != 1 {
			t.Fatalf("FD %d close count=%d, want exactly 1 (zero leak / zero double-close)", fd, got)
		}
	}
}

func TestProxyEndpointCachePIDFileAndStrictListen(t *testing.T) {
	// 1. proxyEndpointFromLite maps LiteStatus ports and auth accurately.
	epOff := proxyEndpointFromLite(app.LiteStatus{Running: false, MixedPort: 7892})
	if epOff.Running || epOff.SocksAddr != "" {
		t.Fatalf("stopped LiteStatus should return empty endpoint, got %+v", epOff)
	}
	epOn := proxyEndpointFromLite(app.LiteStatus{
		Running:   true,
		MixedPort: 7892,
		HasAuth:   true,
		AuthUser:  "u1",
		AuthPass:  "p1",
	})
	if !epOn.Running || epOn.SocksAddr != "127.0.0.1:7892" || epOn.HTTPAddr != "127.0.0.1:7892" || epOn.Username != "u1" || epOn.Password != "p1" {
		t.Fatalf("unexpected proxyEndpointFromLite: %+v", epOn)
	}

	// 2. proxyEndpointCache caches lock-free across concurrent reads.
	tmpDir := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir:        filepath.Join(tmpDir, "config"),
		GeodataDir:       filepath.Join(tmpDir, "geodata"),
		HooksDir:         filepath.Join(tmpDir, "hooks.d"),
		MihomoBin:        filepath.Join(tmpDir, "missing-mihomo"),
		PIDFile:          filepath.Join(tmpDir, "mihomo.pid"),
		InternalCtl:      pickFreeLoopbackAddr("127.0.0.1:0"),
		OpenWrtProxyMode: "tproxy",
		EnsureDNSListen:  "127.0.0.1:1053",
	}, "3.8.0-android-test")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	defer svc.Shutdown()

	cache := newProxyEndpointCache(svc, 50*time.Millisecond)
	defer cache.Close()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				_ = cache.Get()
			}
		}()
	}
	wg.Wait()

	// 3. listenLoopbackStrict must fail fast when explicit port is occupied,
	// while still supporting explicit "127.0.0.1:0".
	ln1, addr1, err := listenLoopbackStrict("127.0.0.1:0")
	if err != nil {
		t.Fatalf("listenLoopbackStrict(:0) failed: %v", err)
	}
	defer ln1.Close()
	if ln2, _, err := listenLoopbackStrict(addr1); err == nil {
		_ = ln2.Close()
		t.Fatalf("expected listenLoopbackStrict(%s) to fail fast when port is occupied", addr1)
	}

	// 4. writeSelfPIDFile / removeSelfPIDFile only removes file if PID matches self.
	pidPath := filepath.Join(tmpDir, "glashd.pid")
	writeSelfPIDFile(pidPath)
	raw, err := os.ReadFile(pidPath)
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		t.Fatalf("writeSelfPIDFile failed: %v %q", err, string(raw))
	}
	// Overwrite with another PID -> removeSelfPIDFile must NOT delete it.
	_ = os.WriteFile(pidPath, []byte("999999\n"), 0o600)
	removeSelfPIDFile(pidPath)
	if _, err := os.Stat(pidPath); err != nil {
		t.Fatalf("removeSelfPIDFile erroneously deleted another PID's file: %v", err)
	}
	writeSelfPIDFile(pidPath)
	removeSelfPIDFile(pidPath)
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("removeSelfPIDFile did not remove own PID file: %v", err)
	}

	// 5. watchParentStdinEOF fires immediately when parent pipe closes.
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	if !isPipeOrSocket(pr) {
		t.Fatal("expected os.Pipe reader to be detected by isPipeOrSocket")
	}
	eofFired := make(chan struct{}, 1)
	go watchParentStdinEOF(pr, func() { eofFired <- struct{}{} })
	_ = pw.Close()
	select {
	case <-eofFired:
	case <-time.After(2 * time.Second):
		t.Fatal("watchParentStdinEOF did not trigger on pipe close")
	}

	// 6. Verify /android/boot forwards Set-Cookie cleanly via headerCaptureResponseWriter
	// (without net/http/httptest) when a secret is configured.
	st, err := svc.Store().LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	st.Secret = "android-test-secret"
	if err := svc.Store().SaveSettings(st); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	tun := newTunEngine(cache.Get, "127.0.0.1:1053")
	srv := newAndroidHTTPServer(svc, api.NewServer(svc).Handler(), "", "boot-cookie-nonce", "", filepath.Join(tmpDir, "config"), "127.0.0.1:1053", tun)
	defer srv.Close()

	bootReq := httptest.NewRequest(http.MethodGet, "/android/boot?nonce=boot-cookie-nonce", nil)
	bootReq.RemoteAddr = "127.0.0.1:43210"
	bootRec := httptest.NewRecorder()
	srv.ServeHTTP(bootRec, bootReq)
	if bootRec.Code != http.StatusFound {
		t.Fatalf("expected 302 from /android/boot, got %d", bootRec.Code)
	}
	if cookies := bootRec.Header().Values("Set-Cookie"); len(cookies) == 0 {
		t.Fatal("expected Set-Cookie header from /android/boot when secret is configured")
	}
}

func TestDNSConcurrentDetachNoWaitGroupPanic(t *testing.T) {
	// Blackhole DNS listener so queries stay in-flight while Detach() fires concurrently.
	dnsSrv, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer dnsSrv.Close()

	engine := newTunEngine(func() proxyEndpoint {
		return proxyEndpoint{Running: true, SocksAddr: "127.0.0.1:7892"}
	}, dnsSrv.LocalAddr().String())
	engine.dnsUDPTimeout = 300 * time.Millisecond

	dnsQuery := []byte{0x12, 0x34, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0, 'q'}

	// Hammer concurrent DNS injections across repeated Attach/Detach cycles under -race.
	for cycle := range 20 {
		chEP := channel.New(64, 1500, "")
		if err := engine.AttachLinkEndpoint(chEP, 1500, false, dnsSrv.LocalAddr().String(), func() { chEP.Close() }); err != nil {
			t.Fatalf("cycle %d AttachLinkEndpoint: %v", cycle, err)
		}

		stopInject := make(chan struct{})
		var injectWG sync.WaitGroup
		for worker := range 4 {
			injectWG.Add(1)
			go func(w int) {
				defer injectWG.Done()
				for i := range 20 {
					select {
					case <-stopInject:
						return
					default:
					}
					raw := buildIPv4UDPPacket([4]byte{172, 19, 0, 1}, uint16(41000+w*100+i), [4]byte{198, 19, 0, 2}, 53, dnsQuery)
					pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(raw)})
					chEP.InjectInbound(header.IPv4ProtocolNumber, pkt)
					pkt.DecRef()
				}
			}(worker)
		}

		time.Sleep(3 * time.Millisecond)
		engine.Detach()
		close(stopInject)
		injectWG.Wait()
	}

	if got := engine.Stats().ActiveUDP; got != 0 {
		t.Fatalf("expected activeUDP=0 after concurrent DNS Attach/Detach stress, got %d", got)
	}
}

func TestDNSNoFallbackLeakWhenMihomoRunning(t *testing.T) {
	// 1. Mock Mihomo DNS that intentionally drops/times out packets.
	blackholeMihomoDNS, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer blackholeMihomoDNS.Close()

	// 2. Mock public fallback DNS (standing in for 223.5.5.5:53) that records every packet received.
	fallbackDNS, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer fallbackDNS.Close()

	var fallbackHits atomic.Int32
	fallbackReply := []byte{0x44, 0x55, 0x81, 0x80, 0, 1, 0, 1, 0, 0, 0, 0, 'f', 'b'}
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := fallbackDNS.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n > 0 {
				fallbackHits.Add(1)
				_, _ = fallbackDNS.WriteToUDP(fallbackReply, addr)
			}
		}
	}()

	var mihomoRunning atomic.Bool
	mihomoRunning.Store(true)

	engine := newTunEngine(func() proxyEndpoint {
		if mihomoRunning.Load() {
			return proxyEndpoint{Running: true, SocksAddr: "127.0.0.1:7892"}
		}
		return proxyEndpoint{Running: false}
	}, blackholeMihomoDNS.LocalAddr().String())
	engine.dnsFallbackServer = fallbackDNS.LocalAddr().String()
	engine.dnsUDPTimeout = 150 * time.Millisecond

	chEP := channel.New(32, 1500, "")
	if err := engine.AttachLinkEndpoint(chEP, 1500, false, blackholeMihomoDNS.LocalAddr().String(), func() { chEP.Close() }); err != nil {
		t.Fatalf("AttachLinkEndpoint: %v", err)
	}
	defer engine.Detach()

	// Case A: Mihomo is running and its DNS times out -> MUST NOT leak to fallback DNS.
	queryA := []byte{0x44, 0x55, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0, 'a'}
	rawA := buildIPv4UDPPacket([4]byte{172, 19, 0, 1}, 54001, [4]byte{198, 19, 0, 2}, 53, queryA)
	pktA := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(rawA)})
	chEP.InjectInbound(header.IPv4ProtocolNumber, pktA)
	pktA.DecRef()

	// Wait past dnsUDPTimeout (150ms) until DNS worker finishes.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if engine.Stats().TotalDNS >= 1 && engine.Stats().ActiveUDP == 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if hits := fallbackHits.Load(); hits != 0 {
		t.Fatalf("privacy/Fake-IP leak: fallback DNS received %d packets while Mihomo was running", hits)
	}

	// Case B: Mihomo is stopped (!ep.Running) -> fallback DNS IS allowed and answers cleanly.
	mihomoRunning.Store(false)
	rawB := buildIPv4UDPPacket([4]byte{172, 19, 0, 1}, 54002, [4]byte{198, 19, 0, 2}, 53, queryA)
	pktB := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(rawB)})
	chEP.InjectInbound(header.IPv4ProtocolNumber, pktB)
	pktB.DecRef()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	reply := chEP.ReadContext(ctx)
	if reply == nil {
		t.Fatal("expected fallback DNS reply when Mihomo is stopped")
	}
	rawReply := reply.ToView().AsSlice()
	reply.DecRef()
	udpHdr := header.UDP(header.IPv4(rawReply).Payload())
	if !bytes.Equal(udpHdr.Payload(), fallbackReply) {
		t.Fatalf("fallback DNS reply mismatch: got %x want %x", udpHdr.Payload(), fallbackReply)
	}
	if hits := fallbackHits.Load(); hits != 1 {
		t.Fatalf("expected exactly 1 fallback DNS hit when Mihomo stopped, got %d", hits)
	}
}

func TestAndroidUIHandlerStaticMissing404AndSPAFallback(t *testing.T) {
	webDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<!doctype html><title>Glash</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(webDir, "flags"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "flags", "us.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := newAndroidUIHandler(os.DirFS(webDir))

	// Missing static assets must return HTTP 404 (not 200 index.html).
	for _, p := range []string{
		"/flags/zz.svg",
		"/flags-rect/zz.svg",
		"/assets/nonexistent.js",
		"/favicon.ico",
		"/manifest.webmanifest",
		"/ui/flags/missing.svg",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", p, rec.Code)
		}
	}

	// Present static asset returns 200 with its actual content.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/flags/us.svg", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "<svg/>" {
		t.Fatalf("GET /flags/us.svg = %d body=%q, want 200 <svg/>", rec.Code, rec.Body.String())
	}

	// SPA routes still fall back to index.html with 200 OK.
	for _, p := range []string{"/", "/proxies", "/rules", "/ui/settings"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>Glash</title>") {
			t.Fatalf("GET %s = %d body=%q, want 200 SPA index", p, rec.Code, rec.Body.String())
		}
	}
}

func TestTunIPCSystemDNSAndFallbackFiltering(t *testing.T) {
	sockDir, err := os.MkdirTemp("/tmp", "glash-dns-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	defer os.RemoveAll(sockDir)
	sockPath := filepath.Join(sockDir, "tun.sock")
	engine := newTunEngine(func() proxyEndpoint { return proxyEndpoint{} }, "127.0.0.1:1053")

	var (
		mu       sync.Mutex
		gotDNS   []string
		gotPriv  string
		callCnt  int
	)
	srv, err := startTunIPCServer(sockPath, engine, tunIPCHooks{
		OnSystemDNS: func(servers []string, privateDNSHost string) {
			engine.SetFallbackDNS(servers)
			mu.Lock()
			gotDNS = append([]string(nil), servers...)
			gotPriv = privateDNSHost
			callCnt++
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("startTunIPCServer failed: %v", err)
	}
	defer srv.Close()

	send := func(cmd string) string {
		conn, err := net.DialTimeout("unix", sockPath, time.Second)
		if err != nil {
			t.Fatalf("dial unix: %v", err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := conn.Write([]byte(cmd + "\n")); err != nil {
			t.Fatalf("write %q: %v", cmd, err)
		}
		resp, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil {
			t.Fatalf("read resp for %q: %v", cmd, err)
		}
		return strings.TrimSpace(resp)
	}

	if resp := send("SYSTEM_DNS 127.0.0.1,fe80::1,198.19.0.2,192.168.1.1,223.5.5.5 dns.alidns.com"); resp != "OK" {
		t.Fatalf("SYSTEM_DNS resp = %q, want OK", resp)
	}
	mu.Lock()
	if callCnt != 1 || len(gotDNS) != 5 || gotPriv != "dns.alidns.com" {
		mu.Unlock()
		t.Fatalf("unexpected OnSystemDNS callback: cnt=%d dns=%v priv=%q", callCnt, gotDNS, gotPriv)
	}
	mu.Unlock()
	if fb := engine.effectiveDNSFallback(); fb != "192.168.1.1:53" {
		t.Fatalf("effectiveDNSFallback = %q, want 192.168.1.1:53", fb)
	}

	if resp := send("SYSTEM_DNS -"); resp != "OK" {
		t.Fatalf("SYSTEM_DNS clear resp = %q, want OK", resp)
	}
	if fb := engine.effectiveDNSFallback(); fb != tunDNSFallbackServer {
		t.Fatalf("effectiveDNSFallback after clear = %q, want %q", fb, tunDNSFallbackServer)
	}
}
