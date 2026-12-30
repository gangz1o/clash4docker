package relay

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type LocalTunnelTarget struct {
	ID         string `json:"id"`
	EndpointID string `json:"endpointId"`
	LocalAddr  string `json:"localAddr"` // strictly loopback 127.0.0.1:<port> or [::1]:<port>
	RemotePort int    `json:"remotePort"`
	Transport  string `json:"transport"` // "tcp" | "udp" | "both"
}

type ClientConfig struct {
	Enabled            bool
	ServerAddr         string
	Token              string
	CertFingerprint    string
	ServerName         string
	InsecureSkipVerify bool
	Tunnels            []LocalTunnelTarget
}

type ClientStatus struct {
	Enabled           bool                `json:"enabled"`
	State             string              `json:"state"` // "disabled" | "connecting" | "connected" | "error"
	ServerAddr        string              `json:"serverAddr,omitempty"`
	ConnectedAt       *time.Time          `json:"connectedAt,omitempty"`
	LastHeartbeatAt   *time.Time          `json:"lastHeartbeatAt,omitempty"`
	LatencyMs         int64               `json:"latencyMs"`
	ActiveTCPStreams  int64               `json:"activeTcpStreams"`
	ActiveUDPSessions int                 `json:"activeUdpSessions"`
	BytesTx           int64               `json:"bytesTx"`
	BytesRx           int64               `json:"bytesRx"`
	ReconnectCount    int                 `json:"reconnectCount"`
	LastError         string              `json:"lastError,omitempty"`
	Tunnels           []LocalTunnelTarget `json:"tunnels,omitempty"`
}

// Manager supervises the long-running outbound reverse relay client inside glashd.
type Manager struct {
	mu      sync.Mutex
	cfg     ClientConfig
	cancel  context.CancelFunc
	done    chan struct{}
	onEvent func(level, msg string)

	stateMu         sync.RWMutex
	state           string
	connectedAt     *time.Time
	lastHeartbeatAt *time.Time
	latencyMs       int64
	reconnectCount  int
	lastError       string
	activeUDPCount  int

	activeTCP atomic.Int64
	bytesTx   atomic.Int64
	bytesRx   atomic.Int64
}

func NewManager(onEvent func(level, msg string)) *Manager {
	return &Manager{
		state:   "disabled",
		onEvent: onEvent,
	}
}

func (m *Manager) Apply(cfg ClientConfig) {
	m.mu.Lock()
	if reflect.DeepEqual(m.cfg, cfg) && (m.cancel != nil || !cfg.Enabled) {
		m.mu.Unlock()
		return
	}
	prevCancel := m.cancel
	prevDone := m.done
	m.cancel = nil
	m.done = nil
	m.cfg = cloneClientConfig(cfg)
	m.mu.Unlock()

	if prevCancel != nil {
		prevCancel()
		if prevDone != nil {
			<-prevDone
		}
	}

	if !cfg.Enabled || strings.TrimSpace(cfg.ServerAddr) == "" || len(cfg.Tunnels) == 0 {
		m.stateMu.Lock()
		m.state = "disabled"
		m.connectedAt = nil
		m.lastHeartbeatAt = nil
		m.latencyMs = 0
		m.activeUDPCount = 0
		m.lastError = ""
		m.stateMu.Unlock()
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	m.mu.Lock()
	m.cancel = cancel
	m.done = done
	m.mu.Unlock()

	go func() {
		defer close(done)
		m.runLoop(ctx, cloneClientConfig(cfg))
	}()
}

func (m *Manager) Stop() {
	m.Apply(ClientConfig{Enabled: false})
}

func (m *Manager) Status() ClientStatus {
	m.mu.Lock()
	cfg := cloneClientConfig(m.cfg)
	m.mu.Unlock()

	m.stateMu.RLock()
	st := ClientStatus{
		Enabled:           cfg.Enabled,
		State:             m.state,
		ServerAddr:        cfg.ServerAddr,
		LatencyMs:         m.latencyMs,
		ActiveTCPStreams:  m.activeTCP.Load(),
		ActiveUDPSessions: m.activeUDPCount,
		BytesTx:           m.bytesTx.Load(),
		BytesRx:           m.bytesRx.Load(),
		ReconnectCount:    m.reconnectCount,
		LastError:         m.lastError,
		Tunnels:           cfg.Tunnels,
	}
	if m.connectedAt != nil {
		t := *m.connectedAt
		st.ConnectedAt = &t
	}
	if m.lastHeartbeatAt != nil {
		t := *m.lastHeartbeatAt
		st.LastHeartbeatAt = &t
	}
	m.stateMu.RUnlock()
	return st
}

func (m *Manager) runLoop(ctx context.Context, cfg ClientConfig) {
	// Security guard: verify every target LocalAddr points strictly to loopback.
	targets := make(map[string]LocalTunnelTarget, len(cfg.Tunnels))
	specs := make([]TunnelSpec, 0, len(cfg.Tunnels))
	hasUDP := false
	for _, t := range cfg.Tunnels {
		if err := validateLoopbackAddr(t.LocalAddr); err != nil {
			m.setStateError(err.Error())
			return
		}
		targets[t.ID] = t
		specs = append(specs, TunnelSpec{
			ID:         t.ID,
			Transport:  t.Transport,
			RemotePort: t.RemotePort,
		})
		if t.Transport == "udp" || t.Transport == "both" {
			hasUDP = true
		}
	}

	tlsCfg, err := buildClientTLSConfig(cfg.ServerAddr, cfg.ServerName, cfg.CertFingerprint, cfg.InsecureSkipVerify)
	if err != nil {
		m.setStateError(err.Error())
		return
	}

	backoffs := []time.Duration{1 * time.Second, 2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second}
	attempt := 0
	for {
		if ctx.Err() != nil {
			return
		}
		m.stateMu.Lock()
		m.state = "connecting"
		if attempt > 0 {
			m.reconnectCount++
		}
		m.stateMu.Unlock()

		err := m.runSingleSession(ctx, cfg, tlsCfg, specs, targets, hasUDP)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			m.setStateError(err.Error())
			if m.onEvent != nil && attempt == 0 {
				m.onEvent("warn", fmt.Sprintf("回家中继隧道断开（%s）: %v", cfg.ServerAddr, err))
			}
		}
		delay := backoffs[attempt]
		if attempt < len(backoffs)-1 {
			attempt++
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (m *Manager) runSingleSession(
	ctx context.Context,
	cfg ClientConfig,
	tlsCfg *tls.Config,
	specs []TunnelSpec,
	targets map[string]LocalTunnelTarget,
	hasUDP bool,
) error {
	ctrlConn, resp, err := dialAndAuth(ctx, cfg.ServerAddr, tlsCfg, cfg.Token, authRequest{
		Role:    "control",
		Tunnels: specs,
	})
	if err != nil {
		return err
	}
	defer ctrlConn.Close()

	now := time.Now().UTC()
	m.stateMu.Lock()
	m.state = "connected"
	m.connectedAt = &now
	m.lastHeartbeatAt = &now
	m.lastError = ""
	m.stateMu.Unlock()
	if m.onEvent != nil {
		m.onEvent("info", fmt.Sprintf("回家中继隧道已连接 %s（%d 个入口生效）", cfg.ServerAddr, len(specs)))
	}

	sessCtx, cancelSess := context.WithCancel(ctx)
	var sessWg sync.WaitGroup
	defer func() {
		cancelSess()
		_ = ctrlConn.Close()
		sessWg.Wait()
	}()

	// Cancel control reads promptly when session context cancels.
	sessWg.Add(1)
	go func() {
		defer sessWg.Done()
		<-sessCtx.Done()
		_ = ctrlConn.Close()
	}()

	ctrl := newFramedConn(ctrlConn)
	tcpSem := make(chan struct{}, effectiveMaxTCPStreams())

	if hasUDP {
		sessWg.Add(1)
		go func() {
			defer sessWg.Done()
			m.runUDPCarrier(sessCtx, cfg, tlsCfg, resp.SessionID, targets)
		}()
	}

	sessWg.Add(1)
	go func() {
		defer sessWg.Done()
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		// Send an immediate ping to populate LatencyMs right away.
		var ts [8]byte
		binary.BigEndian.PutUint64(ts[:], uint64(time.Now().UnixNano()))
		_ = ctrl.WriteFrame(framePing, ts[:])
		for {
			select {
			case <-sessCtx.Done():
				return
			case <-ticker.C:
				binary.BigEndian.PutUint64(ts[:], uint64(time.Now().UnixNano()))
				if err := ctrl.WriteFrame(framePing, ts[:]); err != nil {
					cancelSess()
					return
				}
			}
		}
	}()

	for {
		ft, payload, err := ctrl.ReadFrame(time.Now().Add(pongTimeout))
		if err != nil {
			return err
		}
		switch ft {
		case framePong:
			hb := time.Now().UTC()
			var rtt int64
			if len(payload) == 8 {
				sent := int64(binary.BigEndian.Uint64(payload))
				if delta := time.Now().UnixNano() - sent; delta >= 0 {
					rtt = delta / int64(time.Millisecond)
				}
			}
			m.stateMu.Lock()
			m.lastHeartbeatAt = &hb
			m.latencyMs = rtt
			m.stateMu.Unlock()
		case frameOpenTCP:
			var req openTCPPayload
			if json.Unmarshal(payload, &req) == nil {
				if target, ok := targets[req.TunnelID]; ok {
					select {
					case tcpSem <- struct{}{}:
						sessWg.Add(1)
						go func(streamID string, t LocalTunnelTarget) {
							defer func() {
								<-tcpSem
								sessWg.Done()
							}()
							m.handleOpenTCP(sessCtx, cfg, tlsCfg, resp.SessionID, streamID, t)
						}(req.StreamID, target)
					default:
						// Saturated under burst/scan; drop gracefully to protect router RAM.
					}
				}
			}
		case frameCloseSession:
			return fmt.Errorf("中继服务端关闭会话: %s", string(payload))
		}
	}
}

func (m *Manager) handleOpenTCP(
	ctx context.Context,
	cfg ClientConfig,
	tlsCfg *tls.Config,
	sessionID, streamID string,
	target LocalTunnelTarget,
) {
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	localDialer := &net.Dialer{Timeout: 5 * time.Second}
	localConn, err := localDialer.DialContext(dialCtx, "tcp", target.LocalAddr)
	if err != nil {
		return
	}
	remoteConn, _, err := dialAndAuth(dialCtx, cfg.ServerAddr, tlsCfg, cfg.Token, authRequest{
		Role:      "data_tcp",
		SessionID: sessionID,
		StreamID:  streamID,
	})
	if err != nil {
		_ = localConn.Close()
		return
	}

	// Interrupt active bridged connections immediately when relay session stops.
	bridgeDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = localConn.Close()
			_ = remoteConn.Close()
		case <-bridgeDone:
		}
	}()

	m.activeTCP.Add(1)
	defer m.activeTCP.Add(-1)

	bridgeStreams(localConn, remoteConn, func(tx, rx int64) {
		if tx > 0 {
			m.bytesTx.Add(tx)
		}
		if rx > 0 {
			m.bytesRx.Add(rx)
		}
	})
	close(bridgeDone)
}

type localUDPSession struct {
	sessionID uint32
	tunnelID  string
	conn      *net.UDPConn
	lastSeen  int64
}

func (m *Manager) runUDPCarrier(
	ctx context.Context,
	cfg ClientConfig,
	tlsCfg *tls.Config,
	sessionID string,
	targets map[string]LocalTunnelTarget,
) {
	maxUDP := effectiveMaxUDPSessions()
	for ctx.Err() == nil {
		dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		conn, _, err := dialAndAuth(dialCtx, cfg.ServerAddr, tlsCfg, cfg.Token, authRequest{
			Role:      "data_udp",
			SessionID: sessionID,
		})
		cancel()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}

		carrier := newFramedConn(conn)
		uCtx, uCancel := context.WithCancel(ctx)
		var uWg sync.WaitGroup
		uWg.Add(1)
		go func() {
			defer uWg.Done()
			<-uCtx.Done()
			_ = conn.Close()
		}()

		var mu sync.Mutex
		sessions := map[uint32]*localUDPSession{}
		updateCount := func() {
			m.stateMu.Lock()
			m.activeUDPCount = len(sessions)
			m.stateMu.Unlock()
		}

		// Reap idle local UDP sockets
		uWg.Add(1)
		go func() {
			defer uWg.Done()
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-uCtx.Done():
					return
				case <-ticker.C:
					cutoff := time.Now().Add(-udpIdleTimeout).UnixNano()
					mu.Lock()
					for sid, ls := range sessions {
						if atomic.LoadInt64(&ls.lastSeen) < cutoff {
							_ = ls.conn.Close()
							delete(sessions, sid)
						}
					}
					mu.Unlock()
					updateCount()
				}
			}
		}()

		// Keep UDP carrier alive
		uWg.Add(1)
		go func() {
			defer uWg.Done()
			ticker := time.NewTicker(pingInterval)
			defer ticker.Stop()
			for {
				select {
				case <-uCtx.Done():
					return
				case <-ticker.C:
					if err := carrier.WriteFrame(framePing, nil); err != nil {
						uCancel()
						return
					}
				}
			}
		}()

		for {
			ft, payload, rErr := carrier.ReadFrame(time.Now().Add(pongTimeout * 2))
			if rErr != nil {
				break
			}
			if ft != frameUDPPacket {
				continue
			}
			sid, tid, data, decErr := decodeUDPPacket(payload)
			if decErr != nil {
				continue
			}
			target, ok := targets[tid]
			if !ok {
				continue
			}

			mu.Lock()
			ls := sessions[sid]
			if ls == nil && len(sessions) < maxUDP {
				raddr, rErr := net.ResolveUDPAddr("udp", target.LocalAddr)
				if rErr == nil {
					if uc, dErr := net.DialUDP("udp", nil, raddr); dErr == nil {
						ls = &localUDPSession{
							sessionID: sid,
							tunnelID:  tid,
							conn:      uc,
							lastSeen:  time.Now().UnixNano(),
						}
						sessions[sid] = ls
						uWg.Add(1)
						go func(s *localUDPSession) {
							defer uWg.Done()
							bufPtr := udpBufPool.Get().(*[]byte)
							defer udpBufPool.Put(bufPtr)
							buf := *bufPtr
							for {
								_ = s.conn.SetReadDeadline(time.Now().Add(udpIdleTimeout))
								n, err := s.conn.Read(buf)
								if err != nil {
									return
								}
								if n <= 0 {
									continue
								}
								atomic.StoreInt64(&s.lastSeen, time.Now().UnixNano())
								m.bytesTx.Add(int64(n))
								pkt, encErr := encodeUDPPacket(s.sessionID, s.tunnelID, buf[:n])
								if encErr == nil {
									_ = carrier.WriteFrame(frameUDPPacket, pkt)
								}
							}
						}(ls)
					}
				}
			}
			mu.Unlock()
			updateCount()

			if ls != nil {
				atomic.StoreInt64(&ls.lastSeen, time.Now().UnixNano())
				if n, wErr := ls.conn.Write(data); wErr == nil && n > 0 {
					m.bytesRx.Add(int64(n))
				}
			}
		}

		uCancel()
		mu.Lock()
		for _, ls := range sessions {
			_ = ls.conn.Close()
		}
		sessions = map[uint32]*localUDPSession{}
		mu.Unlock()
		uWg.Wait()
		updateCount()
	}
}

func dialAndAuth(ctx context.Context, serverAddr string, tlsCfg *tls.Config, token string, req authRequest) (net.Conn, authResponse, error) {
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 15 * time.Second},
		Config:    tlsCfg.Clone(),
	}
	conn, err := dialer.DialContext(ctx, "tcp", serverAddr)
	if err != nil {
		return nil, authResponse{}, fmt.Errorf("连接中继 %s 失败: %w", serverAddr, err)
	}
	_ = conn.SetDeadline(time.Now().Add(authReadTimeout))
	var challenge [36]byte
	if _, err := io.ReadFull(conn, challenge[:]); err != nil {
		_ = conn.Close()
		return nil, authResponse{}, fmt.Errorf("读取中继握手挑战失败: %w", err)
	}
	if string(challenge[:4]) != protocolMagic {
		_ = conn.Close()
		return nil, authResponse{}, errors.New("中继协议魔数不匹配")
	}
	req.MAC = computeAuthMAC(token, challenge[4:], req.Role, req.SessionID, req.StreamID)
	if err := writeJSONMsg(conn, req); err != nil {
		_ = conn.Close()
		return nil, authResponse{}, err
	}
	var resp authResponse
	if err := readJSONMsg(conn, &resp); err != nil {
		_ = conn.Close()
		return nil, authResponse{}, fmt.Errorf("读取中继认证响应失败: %w", err)
	}
	if !resp.OK {
		_ = conn.Close()
		return nil, resp, fmt.Errorf("中继认证拒绝: %s", resp.Error)
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, resp, nil
}

func (m *Manager) setStateError(msg string) {
	m.stateMu.Lock()
	m.state = "error"
	m.lastError = msg
	m.connectedAt = nil
	m.stateMu.Unlock()
}

func validateLoopbackAddr(addr string) error {
	h, p, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil || p == "" {
		return fmt.Errorf("本地目标地址无效: %q", addr)
	}
	ip, err := netip.ParseAddr(h)
	if err != nil || !ip.IsLoopback() {
		return fmt.Errorf("安全策略限制中继仅允许转发至本机回环地址，拒绝 %q", addr)
	}
	return nil
}

func cloneClientConfig(c ClientConfig) ClientConfig {
	out := c
	if c.Tunnels != nil {
		out.Tunnels = append([]LocalTunnelTarget{}, c.Tunnels...)
	}
	return out
}
