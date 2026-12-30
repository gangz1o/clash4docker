package relay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
)

type ServerConfig struct {
	ListenAddr   string
	Token        string
	MinPort      int
	MaxPort      int
	CertFile     string
	KeyFile      string
	DataDir      string
	BindHost     string // default "0.0.0.0" (or "::" for dual-stack)
	Logger       func(format string, args ...any)
}

type Server struct {
	cfg             ServerConfig
	tlsCert         tls.Certificate
	certFingerprint string
	ln              net.Listener

	mu       sync.Mutex
	sessions map[string]*serverSession
	closed   bool
	wg       sync.WaitGroup
}

type pendingTCP struct {
	conn      net.Conn
	createdAt time.Time
	done      chan struct{}
}

type udpClientEntry struct {
	sessionID uint32
	tunnelID  string
	addr      *net.UDPAddr
	udpConn   *net.UDPConn
	lastSeen  int64 // UnixNano
}

type serverSession struct {
	id       string
	server   *Server
	ctrl     *framedConn
	tunnels  []TunnelSpec
	ctx      context.Context
	cancel   context.CancelFunc
	closeOne sync.Once
	wg       sync.WaitGroup

	tcpListeners []net.Listener
	udpConns     map[string]*net.UDPConn

	pendingMu sync.Mutex
	pending   map[string]*pendingTCP

	udpMu       sync.RWMutex
	udpCarrier  *framedConn
	udpByKey    map[string]*udpClientEntry
	udpByID     map[uint32]*udpClientEntry
	nextUDPSess atomic.Uint32
}

func NewServer(cfg ServerConfig) (*Server, error) {
	if strings.TrimSpace(cfg.Token) == "" {
		return nil, errors.New("relay server requires a non-empty --token")
	}
	if strings.TrimSpace(cfg.ListenAddr) == "" {
		cfg.ListenAddr = ":9443"
	}
	if cfg.MinPort <= 0 {
		cfg.MinPort = 20000
	}
	if cfg.MaxPort <= 0 {
		cfg.MaxPort = 29999
	}
	if cfg.MinPort > cfg.MaxPort || cfg.MaxPort > 65535 {
		return nil, fmt.Errorf("invalid port range %d-%d", cfg.MinPort, cfg.MaxPort)
	}
	if strings.TrimSpace(cfg.BindHost) == "" {
		cfg.BindHost = ""
	}
	if cfg.Logger == nil {
		cfg.Logger = log.Printf
	}

	cert, fp, err := loadOrCreateServerCert(cfg.CertFile, cfg.KeyFile, cfg.DataDir)
	if err != nil {
		return nil, err
	}
	return &Server{
		cfg:             cfg,
		tlsCert:         cert,
		certFingerprint: fp,
		sessions:        make(map[string]*serverSession),
	}, nil
}

func (s *Server) CertFingerprint() string { return s.certFingerprint }

func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln == nil {
		return s.cfg.ListenAddr
	}
	return s.ln.Addr().String()
}

func (s *Server) Start() error {
	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{s.tlsCert},
	}
	ln, err := tls.Listen("tcp", s.cfg.ListenAddr, tlsCfg)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.acceptLoop(ln)
	}()
	return nil
}

func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	ln := s.ln
	sessions := make([]*serverSession, 0, len(s.sessions))
	for _, sess := range s.sessions {
		sessions = append(sessions, sess)
	}
	s.sessions = map[string]*serverSession{}
	s.mu.Unlock()

	if ln != nil {
		_ = ln.Close()
	}
	for _, sess := range sessions {
		sess.close("server shutdown")
	}
	s.wg.Wait()
	return nil
}

func (s *Server) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return
			}
			continue
		}
		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			s.handleConn(c)
		}(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		_ = conn.Close()
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(authReadTimeout))
	if _, err := conn.Write(append([]byte(protocolMagic), nonce...)); err != nil {
		_ = conn.Close()
		return
	}

	var req authRequest
	if err := readJSONMsg(conn, &req); err != nil {
		_ = conn.Close()
		return
	}
	if !verifyAuthMAC(s.cfg.Token, nonce, req) {
		_ = writeJSONMsg(conn, authResponse{OK: false, Error: "authentication failed"})
		_ = conn.Close()
		return
	}
	_ = conn.SetDeadline(time.Time{})

	switch req.Role {
	case "control":
		s.handleControlSession(conn, req)
	case "data_tcp":
		s.handleDataTCP(conn, req)
	case "data_udp":
		s.handleDataUDP(conn, req)
	default:
		_ = writeJSONMsg(conn, authResponse{OK: false, Error: "unknown role"})
		_ = conn.Close()
	}
}

func (s *Server) handleControlSession(conn net.Conn, req authRequest) {
	if len(req.Tunnels) == 0 {
		_ = writeJSONMsg(conn, authResponse{OK: false, Error: "no tunnels requested"})
		_ = conn.Close()
		return
	}
	requestedPorts := map[int]bool{}
	for _, t := range req.Tunnels {
		if t.ID == "" || t.RemotePort < s.cfg.MinPort || t.RemotePort > s.cfg.MaxPort {
			_ = writeJSONMsg(conn, authResponse{
				OK:    false,
				Error: fmt.Sprintf("port %d out of allowed range %d-%d", t.RemotePort, s.cfg.MinPort, s.cfg.MaxPort),
			})
			_ = conn.Close()
			return
		}
		if requestedPorts[t.RemotePort] {
			_ = writeJSONMsg(conn, authResponse{OK: false, Error: fmt.Sprintf("duplicate remote port %d", t.RemotePort)})
			_ = conn.Close()
			return
		}
		requestedPorts[t.RemotePort] = true
	}

	// Preempt any stale session holding overlapping remote ports so reconnects succeed instantly.
	s.mu.Lock()
	var toEvict []*serverSession
	for id, existing := range s.sessions {
		for _, et := range existing.tunnels {
			if requestedPorts[et.RemotePort] {
				toEvict = append(toEvict, existing)
				delete(s.sessions, id)
				break
			}
		}
	}
	s.mu.Unlock()
	for _, old := range toEvict {
		old.close("replaced by newer authenticated session")
	}

	ctx, cancel := context.WithCancel(context.Background())
	sessID := newRandomHex(12)
	sess := &serverSession{
		id:       sessID,
		server:   s,
		ctrl:     newFramedConn(conn),
		tunnels:  req.Tunnels,
		ctx:      ctx,
		cancel:   cancel,
		udpConns: make(map[string]*net.UDPConn),
		pending:  make(map[string]*pendingTCP),
		udpByKey: make(map[string]*udpClientEntry),
		udpByID:  make(map[uint32]*udpClientEntry),
	}

	// Bind requested TCP/UDP ports on VPS.
	for _, t := range req.Tunnels {
		bindAddr := net.JoinHostPort(s.cfg.BindHost, fmt.Sprintf("%d", t.RemotePort))
		if t.Transport == "tcp" || t.Transport == "both" {
			tcpLn, err := net.Listen("tcp", bindAddr)
			if err != nil {
				sess.close("bind failed")
				_ = writeJSONMsg(conn, authResponse{OK: false, Error: fmt.Sprintf("listen tcp %s failed: %v", bindAddr, err)})
				_ = conn.Close()
				return
			}
			sess.tcpListeners = append(sess.tcpListeners, tcpLn)
			sess.wg.Add(1)
			go func(spec TunnelSpec, l net.Listener) {
				defer sess.wg.Done()
				sess.acceptTCPTunnel(spec, l)
			}(t, tcpLn)
		}
		if t.Transport == "udp" || t.Transport == "both" {
			udpAddr, err := net.ResolveUDPAddr("udp", bindAddr)
			if err != nil {
				sess.close("resolve udp failed")
				sess.wg.Wait()
				_ = writeJSONMsg(conn, authResponse{OK: false, Error: err.Error()})
				_ = conn.Close()
				return
			}
			uc, err := net.ListenUDP("udp", udpAddr)
			if err != nil {
				sess.close("bind udp failed")
				sess.wg.Wait()
				_ = writeJSONMsg(conn, authResponse{OK: false, Error: fmt.Sprintf("listen udp %s failed: %v", bindAddr, err)})
				_ = conn.Close()
				return
			}
			sess.udpConns[t.ID] = uc
			sess.wg.Add(1)
			go func(spec TunnelSpec, u *net.UDPConn) {
				defer sess.wg.Done()
				sess.readUDPTunnel(spec, u)
			}(t, uc)
		}
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		sess.close("server closed")
		sess.wg.Wait()
		return
	}
	s.sessions[sessID] = sess
	s.mu.Unlock()

	if err := writeJSONMsg(conn, authResponse{
		OK:        true,
		SessionID: sessID,
		Active:    req.Tunnels,
	}); err != nil {
		sess.close("write auth response failed")
		sess.wg.Wait()
		return
	}

	s.cfg.Logger("[glash-relay] 会话 %s 已建立（远端 %s，映射 %d 个入口）", sessID, conn.RemoteAddr(), len(req.Tunnels))
	sess.wg.Add(1)
	go func() {
		defer sess.wg.Done()
		sess.reapIdleLoop()
	}()
	sess.readControlLoop()

	s.mu.Lock()
	delete(s.sessions, sessID)
	s.mu.Unlock()
	sess.close("control loop ended")
	sess.wg.Wait()
	s.cfg.Logger("[glash-relay] 会话 %s 已断开", sessID)
}

func (s *Server) handleDataTCP(conn net.Conn, req authRequest) {
	s.mu.Lock()
	sess := s.sessions[req.SessionID]
	s.mu.Unlock()
	if sess == nil {
		_ = writeJSONMsg(conn, authResponse{OK: false, Error: "session not found"})
		_ = conn.Close()
		return
	}
	sess.pendingMu.Lock()
	p := sess.pending[req.StreamID]
	if p != nil {
		delete(sess.pending, req.StreamID)
	}
	sess.pendingMu.Unlock()
	if p == nil {
		_ = writeJSONMsg(conn, authResponse{OK: false, Error: "stream not found or expired"})
		_ = conn.Close()
		return
	}
	if err := writeJSONMsg(conn, authResponse{OK: true, SessionID: sess.id}); err != nil {
		_ = p.conn.Close()
		_ = conn.Close()
		return
	}
	close(p.done)

	// Interrupt active bridged sockets immediately when the session or server shuts down
	// (mirroring relay/client.go so Server.Close() never deadlocks on hung TCP peers).
	bridgeDone := make(chan struct{})
	go func() {
		select {
		case <-sess.ctx.Done():
			_ = p.conn.Close()
			_ = conn.Close()
		case <-bridgeDone:
		}
	}()
	bridgeStreams(p.conn, conn, nil)
	close(bridgeDone)
}

func (s *Server) handleDataUDP(conn net.Conn, req authRequest) {
	s.mu.Lock()
	sess := s.sessions[req.SessionID]
	s.mu.Unlock()
	if sess == nil {
		_ = writeJSONMsg(conn, authResponse{OK: false, Error: "session not found"})
		_ = conn.Close()
		return
	}
	if err := writeJSONMsg(conn, authResponse{OK: true, SessionID: sess.id}); err != nil {
		_ = conn.Close()
		return
	}

	carrier := newFramedConn(conn)
	sess.udpMu.Lock()
	if sess.ctx.Err() != nil {
		sess.udpMu.Unlock()
		_ = conn.Close()
		return
	}
	old := sess.udpCarrier
	sess.udpCarrier = carrier
	sess.udpMu.Unlock()
	if old != nil {
		_ = old.conn.Close()
	}

	udpDone := make(chan struct{})
	go func() {
		select {
		case <-sess.ctx.Done():
			_ = conn.Close()
		case <-udpDone:
		}
	}()
	defer close(udpDone)

	for {
		ft, payload, err := carrier.ReadFrame(time.Now().Add(pongTimeout * 2))
		if err != nil {
			break
		}
		if ft == framePing {
			_ = carrier.WriteFrame(framePong, payload)
			continue
		}
		if ft != frameUDPPacket {
			continue
		}
		sid, _, data, decErr := decodeUDPPacket(payload)
		if decErr != nil {
			continue
		}
		sess.udpMu.RLock()
		entry := sess.udpByID[sid]
		sess.udpMu.RUnlock()
		if entry != nil {
			atomic.StoreInt64(&entry.lastSeen, time.Now().UnixNano())
			_, _ = entry.udpConn.WriteToUDP(data, entry.addr)
		}
	}

	sess.udpMu.Lock()
	if sess.udpCarrier == carrier {
		sess.udpCarrier = nil
	}
	sess.udpMu.Unlock()
	_ = conn.Close()
}

func (sess *serverSession) readControlLoop() {
	for {
		ft, payload, err := sess.ctrl.ReadFrame(time.Now().Add(pongTimeout))
		if err != nil {
			return
		}
		switch ft {
		case framePing:
			if err := sess.ctrl.WriteFrame(framePong, payload); err != nil {
				return
			}
		case frameCloseSession:
			return
		}
	}
}

func (sess *serverSession) acceptTCPTunnel(spec TunnelSpec, ln net.Listener) {
	for {
		clientConn, err := ln.Accept()
		if err != nil {
			return
		}
		streamID := newRandomHex(12)
		p := &pendingTCP{
			conn:      clientConn,
			createdAt: time.Now(),
			done:      make(chan struct{}),
		}
		sess.pendingMu.Lock()
		if len(sess.pending) >= maxPendingTCP {
			sess.pendingMu.Unlock()
			_ = clientConn.Close()
			continue
		}
		sess.pending[streamID] = p
		sess.pendingMu.Unlock()

		raw, _ := json.Marshal(openTCPPayload{StreamID: streamID, TunnelID: spec.ID})
		if err := sess.ctrl.WriteFrame(frameOpenTCP, raw); err != nil {
			sess.pendingMu.Lock()
			delete(sess.pending, streamID)
			sess.pendingMu.Unlock()
			_ = clientConn.Close()
			continue
		}

		sess.wg.Add(1)
		go func(id string, pend *pendingTCP) {
			defer sess.wg.Done()
			timer := time.NewTimer(pendingTCPTimeout)
			defer timer.Stop()
			select {
			case <-pend.done:
			case <-timer.C:
				sess.pendingMu.Lock()
				if cur, ok := sess.pending[id]; ok && cur == pend {
					delete(sess.pending, id)
					_ = pend.conn.Close()
				}
				sess.pendingMu.Unlock()
			case <-sess.ctx.Done():
				_ = pend.conn.Close()
			}
		}(streamID, p)
	}
}

func (sess *serverSession) readUDPTunnel(spec TunnelSpec, uc *net.UDPConn) {
	buf := make([]byte, maxUDPPacketBytes)
	for {
		n, remoteAddr, err := uc.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if n <= 0 {
			continue
		}
		key := spec.ID + "|" + remoteAddr.String()
		now := time.Now().UnixNano()

		sess.udpMu.RLock()
		carrier := sess.udpCarrier
		entry := sess.udpByKey[key]
		sess.udpMu.RUnlock()
		if carrier == nil {
			continue
		}

		if entry == nil {
			sess.udpMu.Lock()
			entry = sess.udpByKey[key]
			if entry == nil && len(sess.udpByKey) < maxUDPSessions {
				sid := sess.nextUDPSess.Add(1)
				entry = &udpClientEntry{
					sessionID: sid,
					tunnelID:  spec.ID,
					addr:      remoteAddr,
					udpConn:   uc,
					lastSeen:  now,
				}
				sess.udpByKey[key] = entry
				sess.udpByID[sid] = entry
			}
			sess.udpMu.Unlock()
		}
		if entry == nil {
			continue
		}
		atomic.StoreInt64(&entry.lastSeen, now)
		pkt, encErr := encodeUDPPacket(entry.sessionID, spec.ID, buf[:n])
		if encErr != nil {
			continue
		}
		_ = carrier.WriteFrame(frameUDPPacket, pkt)
	}
}

func (sess *serverSession) reapIdleLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-sess.ctx.Done():
			return
		case <-ticker.C:
			cutoff := time.Now().Add(-udpIdleTimeout).UnixNano()
			sess.udpMu.Lock()
			for k, e := range sess.udpByKey {
				if atomic.LoadInt64(&e.lastSeen) < cutoff {
					delete(sess.udpByKey, k)
					delete(sess.udpByID, e.sessionID)
				}
			}
			sess.udpMu.Unlock()
		}
	}
}

func (sess *serverSession) close(reason string) {
	sess.closeOne.Do(func() {
		sess.cancel()
		_ = sess.ctrl.WriteFrame(frameCloseSession, []byte(reason))
		_ = sess.ctrl.conn.Close()
		for _, ln := range sess.tcpListeners {
			_ = ln.Close()
		}
		for _, uc := range sess.udpConns {
			_ = uc.Close()
		}
		sess.pendingMu.Lock()
		for id, p := range sess.pending {
			_ = p.conn.Close()
			delete(sess.pending, id)
		}
		sess.pendingMu.Unlock()
		sess.udpMu.Lock()
		if sess.udpCarrier != nil {
			_ = sess.udpCarrier.conn.Close()
			sess.udpCarrier = nil
		}
		sess.udpByKey = map[string]*udpClientEntry{}
		sess.udpByID = map[uint32]*udpClientEntry{}
		sess.udpMu.Unlock()
	})
}

func loadOrCreateServerCert(certFile, keyFile, dataDir string) (tls.Certificate, string, error) {
	if certFile != "" && keyFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return tls.Certificate{}, "", fmt.Errorf("load tls cert: %w", err)
		}
		sum := sha256.Sum256(cert.Certificate[0])
		return cert, config.FormatCertFingerprint(sum[:]), nil
	}

	if dataDir != "" {
		cPath := filepath.Join(dataDir, "relay.crt")
		kPath := filepath.Join(dataDir, "relay.key")
		if cert, err := tls.LoadX509KeyPair(cPath, kPath); err == nil {
			sum := sha256.Sum256(cert.Certificate[0])
			return cert, config.FormatCertFingerprint(sum[:]), nil
		}
		certPEM, keyPEM, fp, err := config.GenerateSelfSignedECDSACert("glash-relay")
		if err != nil {
			return tls.Certificate{}, "", err
		}
		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			return tls.Certificate{}, "", err
		}
		if err := config.WriteFileAtomic(cPath, []byte(certPEM), 0o600); err != nil {
			return tls.Certificate{}, "", err
		}
		if err := config.WriteFileAtomic(kPath, []byte(keyPEM), 0o600); err != nil {
			return tls.Certificate{}, "", err
		}
		cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
		return cert, fp, err
	}

	certPEM, keyPEM, fp, err := config.GenerateSelfSignedECDSACert("glash-relay")
	if err != nil {
		return tls.Certificate{}, "", err
	}
	cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	return cert, fp, err
}

func newRandomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = io.ReadFull(rand.Reader, b)
	return hex.EncodeToString(b)
}
