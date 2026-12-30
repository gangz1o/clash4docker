package relay

import (
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestRelayEndToEndTCPUDPAndCertPinning(t *testing.T) {
	// 1. Start local mock TCP echo server (simulates Mihomo Snell/SS/VLESS listener)
	localTCP, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("local tcp listen: %v", err)
	}
	defer localTCP.Close()
	go func() {
		for {
			c, err := localTCP.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	// 2. Start local mock UDP echo server (simulates Mihomo Hysteria2/SS-UDP listener)
	localUDPAddr, _ := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	localUDP, err := net.ListenUDP("udp", localUDPAddr)
	if err != nil {
		t.Fatalf("local udp listen: %v", err)
	}
	defer localUDP.Close()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, addr, err := localUDP.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = localUDP.WriteToUDP(buf[:n], addr)
		}
	}()

	// Pick free remote ports on loopback
	freePort := func() int {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("alloc free port: %v", err)
		}
		p := l.Addr().(*net.TCPAddr).Port
		_ = l.Close()
		return p
	}
	remoteTCPPort := freePort()
	remoteUDPPort := freePort()
	minP, maxP := remoteTCPPort, remoteUDPPort
	if minP > maxP {
		minP, maxP = maxP, minP
	}

	// 3. Start Relay Server
	srv, err := NewServer(ServerConfig{
		ListenAddr: "127.0.0.1:0",
		BindHost:   "127.0.0.1",
		Token:      "super-secret-relay-token",
		MinPort:    minP,
		MaxPort:    maxP,
		DataDir:    t.TempDir(),
		Logger:     func(string, ...any) {},
	})
	if err != nil {
		t.Fatalf("new relay server: %v", err)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("start relay server: %v", err)
	}
	defer srv.Close()

	// 4. Verify wrong certificate fingerprint is rejected
	badMgr := NewManager(nil)
	badMgr.Apply(ClientConfig{
		Enabled:         true,
		ServerAddr:      srv.Addr(),
		Token:           "super-secret-relay-token",
		CertFingerprint: "00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00:00",
		Tunnels: []LocalTunnelTarget{
			{ID: "ep-tcp", EndpointID: "ep-tcp", LocalAddr: localTCP.Addr().String(), RemotePort: remoteTCPPort, Transport: "tcp"},
		},
	})
	waitUntil(t, 3*time.Second, func() bool {
		return badMgr.Status().State == "error"
	})
	badMgr.Stop()

	// 5. Connect Relay Manager with exact SHA-256 fingerprint pinning
	mgr := NewManager(nil)
	defer mgr.Stop()
	mgr.Apply(ClientConfig{
		Enabled:         true,
		ServerAddr:      srv.Addr(),
		Token:           "super-secret-relay-token",
		CertFingerprint: srv.CertFingerprint(),
		Tunnels: []LocalTunnelTarget{
			{ID: "ep-tcp", EndpointID: "ep-tcp", LocalAddr: localTCP.Addr().String(), RemotePort: remoteTCPPort, Transport: "tcp"},
			{ID: "ep-udp", EndpointID: "ep-udp", LocalAddr: localUDP.LocalAddr().String(), RemotePort: remoteUDPPort, Transport: "udp"},
		},
	})
	waitUntil(t, 5*time.Second, func() bool {
		return mgr.Status().State == "connected"
	})

	// 6. Test TCP forwarding through Relay
	tcpConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", remoteTCPPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial remote tcp tunnel: %v", err)
	}
	defer tcpConn.Close()
	_ = tcpConn.SetDeadline(time.Now().Add(3 * time.Second))
	msg := "hello-glash-home-tcp-relay"
	if _, err := tcpConn.Write([]byte(msg)); err != nil {
		t.Fatalf("write tcp: %v", err)
	}
	reply := make([]byte, len(msg))
	if _, err := io.ReadFull(tcpConn, reply); err != nil {
		t.Fatalf("read tcp echo: %v", err)
	}
	if string(reply) != msg {
		t.Fatalf("tcp echo mismatch: got %q want %q", string(reply), msg)
	}

	// 7. Test UDP forwarding through Relay (retry briefly while UDP carrier attaches)
	rUDPAddr, _ := net.ResolveUDPAddr("udp", fmt.Sprintf("127.0.0.1:%d", remoteUDPPort))
	udpClient, err := net.DialUDP("udp", nil, rUDPAddr)
	if err != nil {
		t.Fatalf("dial remote udp tunnel: %v", err)
	}
	defer udpClient.Close()

	udpMsg := "hello-glash-home-udp-hysteria2"
	var gotUDP string
	for attempt := 0; attempt < 20; attempt++ {
		_, _ = udpClient.Write([]byte(udpMsg))
		_ = udpClient.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		buf := make([]byte, 256)
		n, rErr := udpClient.Read(buf)
		if rErr == nil && n > 0 {
			gotUDP = string(buf[:n])
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if gotUDP != udpMsg {
		t.Fatalf("udp echo mismatch: got %q want %q", gotUDP, udpMsg)
	}

	st := mgr.Status()
	if st.BytesTx == 0 || st.BytesRx == 0 {
		t.Fatalf("expected non-zero relay traffic counters: %+v", st)
	}
}

func waitUntil(t *testing.T, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v", timeout)
}

func TestRelayServerCloseUnblocksHungBridgedTCP(t *testing.T) {
	// Local TCP peer accepts a connection and holds it open silently (simulating hung peer).
	peerReady := make(chan struct{})
	peerHold := make(chan struct{})
	localTCP, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("local tcp listen: %v", err)
	}
	defer localTCP.Close()
	go func() {
		c, err := localTCP.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		close(peerReady)
		<-peerHold
	}()
	defer close(peerHold)

	freeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("alloc free port: %v", err)
	}
	remotePort := freeLn.Addr().(*net.TCPAddr).Port
	_ = freeLn.Close()

	srv, err := NewServer(ServerConfig{
		ListenAddr: "127.0.0.1:0",
		BindHost:   "127.0.0.1",
		Token:      "shutdown-test-token",
		MinPort:    remotePort,
		MaxPort:    remotePort,
		Logger:     func(string, ...any) {},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	mgr := NewManager(nil)
	defer mgr.Stop()
	mgr.Apply(ClientConfig{
		Enabled:         true,
		ServerAddr:      srv.Addr(),
		Token:           "shutdown-test-token",
		CertFingerprint: srv.CertFingerprint(),
		Tunnels: []LocalTunnelTarget{
			{ID: "ep-hung", EndpointID: "ep-hung", LocalAddr: localTCP.Addr().String(), RemotePort: remotePort, Transport: "tcp"},
		},
	})
	waitUntil(t, 5*time.Second, func() bool {
		return mgr.Status().State == "connected"
	})

	// Open a client TCP connection through the relay and wait until the bridge is live on both ends.
	clientConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", remotePort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial remote tunnel: %v", err)
	}
	defer clientConn.Close()
	select {
	case <-peerReady:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for bridged TCP peer connection")
	}

	// Server.Close() MUST interrupt the hung TCP bridge and return promptly without deadlocking s.wg.Wait().
	closeDone := make(chan error, 1)
	go func() {
		closeDone <- srv.Close()
	}()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Server.Close() error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Server.Close() deadlocked on hung bridged TCP stream")
	}
}
