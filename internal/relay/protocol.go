package relay

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
)

const (
	protocolMagic     = "GLR1"
	maxFramePayload   = 128 * 1024
	maxUDPPacketBytes = 65507
	frameWriteTimeout = 10 * time.Second
	authReadTimeout   = 10 * time.Second
	pingInterval      = 20 * time.Second
	pongTimeout       = 60 * time.Second
	pendingTCPTimeout = 10 * time.Second
	udpIdleTimeout    = 90 * time.Second
	maxPendingTCP     = 256
	maxUDPSessions    = 256
	tightMaxTCP       = 64
	tightMaxUDP       = 64
)

func effectiveMaxTCPStreams() int {
	if memguard.IsTightMemory() {
		return tightMaxTCP
	}
	return maxPendingTCP
}

func effectiveMaxUDPSessions() int {
	if memguard.IsTightMemory() {
		return tightMaxUDP
	}
	return maxUDPSessions
}

const (
	framePing         byte = 0x01
	framePong         byte = 0x02
	frameOpenTCP      byte = 0x03
	frameUDPPacket    byte = 0x04
	frameCloseSession byte = 0x05
)

type TunnelSpec struct {
	ID         string `json:"id"`
	Transport  string `json:"transport"` // "tcp" | "udp" | "both"
	RemotePort int    `json:"remotePort"`
}

type authRequest struct {
	Role      string       `json:"role"` // "control" | "data_tcp" | "data_udp"
	SessionID string       `json:"sessionId,omitempty"`
	StreamID  string       `json:"streamId,omitempty"`
	MAC       string       `json:"mac"`
	Tunnels   []TunnelSpec `json:"tunnels,omitempty"`
}

type authResponse struct {
	OK        bool         `json:"ok"`
	Error     string       `json:"error,omitempty"`
	SessionID string       `json:"sessionId,omitempty"`
	Active    []TunnelSpec `json:"active,omitempty"`
}

type openTCPPayload struct {
	StreamID string `json:"streamId"`
	TunnelID string `json:"tunnelId"`
}

func computeAuthMAC(token string, nonce []byte, role, sessionID, streamID string) string {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("glash-relay-v1:"))
	mac.Write([]byte(hex.EncodeToString(nonce)))
	mac.Write([]byte(":"))
	mac.Write([]byte(role))
	mac.Write([]byte(":"))
	mac.Write([]byte(sessionID))
	mac.Write([]byte(":"))
	mac.Write([]byte(streamID))
	return hex.EncodeToString(mac.Sum(nil))
}

func verifyAuthMAC(token string, nonce []byte, req authRequest) bool {
	if token == "" {
		return false
	}
	expected := computeAuthMAC(token, nonce, req.Role, req.SessionID, req.StreamID)
	gotBytes, err1 := hex.DecodeString(strings.TrimSpace(req.MAC))
	expBytes, err2 := hex.DecodeString(expected)
	if err1 != nil || err2 != nil || len(gotBytes) != len(expBytes) {
		return false
	}
	return hmac.Equal(gotBytes, expBytes)
}

func writeJSONMsg(conn net.Conn, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(raw) > maxFramePayload {
		return errors.New("json message exceeds limit")
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(raw)))
	_ = conn.SetWriteDeadline(time.Now().Add(authReadTimeout))
	if _, err := conn.Write(hdr[:]); err != nil {
		return err
	}
	_, err = conn.Write(raw)
	return err
}

func readJSONMsg(conn net.Conn, out any) error {
	_ = conn.SetReadDeadline(time.Now().Add(authReadTimeout))
	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > maxFramePayload {
		return fmt.Errorf("invalid message length: %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return err
	}
	return json.Unmarshal(buf, out)
}

type framedConn struct {
	conn    net.Conn
	writeMu sync.Mutex
}

func newFramedConn(conn net.Conn) *framedConn {
	return &framedConn{conn: conn}
}

func (fc *framedConn) WriteFrame(frameType byte, payload []byte) error {
	if len(payload) > maxFramePayload {
		return fmt.Errorf("frame payload too large: %d", len(payload))
	}
	fc.writeMu.Lock()
	defer fc.writeMu.Unlock()
	_ = fc.conn.SetWriteDeadline(time.Now().Add(frameWriteTimeout))
	var hdr [5]byte
	hdr[0] = frameType
	binary.BigEndian.PutUint32(hdr[1:5], uint32(len(payload)))
	if _, err := fc.conn.Write(hdr[:]); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := fc.conn.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func (fc *framedConn) ReadFrame(deadline time.Time) (byte, []byte, error) {
	if !deadline.IsZero() {
		_ = fc.conn.SetReadDeadline(deadline)
	} else {
		_ = fc.conn.SetReadDeadline(time.Time{})
	}
	var hdr [5]byte
	if _, err := io.ReadFull(fc.conn, hdr[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(hdr[1:5])
	if n > maxFramePayload {
		return 0, nil, fmt.Errorf("frame payload too large: %d", n)
	}
	var payload []byte
	if n > 0 {
		payload = make([]byte, n)
		if _, err := io.ReadFull(fc.conn, payload); err != nil {
			return 0, nil, err
		}
	}
	return hdr[0], payload, nil
}

func encodeUDPPacket(sessionID uint32, tunnelID string, data []byte) ([]byte, error) {
	if len(tunnelID) > 128 {
		return nil, errors.New("tunnel id too long")
	}
	if len(data) > maxUDPPacketBytes {
		return nil, errors.New("udp payload too large")
	}
	buf := make([]byte, 6+len(tunnelID)+len(data))
	binary.BigEndian.PutUint32(buf[0:4], sessionID)
	binary.BigEndian.PutUint16(buf[4:6], uint16(len(tunnelID)))
	copy(buf[6:6+len(tunnelID)], tunnelID)
	copy(buf[6+len(tunnelID):], data)
	return buf, nil
}

func decodeUDPPacket(payload []byte) (sessionID uint32, tunnelID string, data []byte, err error) {
	if len(payload) < 6 {
		return 0, "", nil, errors.New("truncated udp frame")
	}
	sessionID = binary.BigEndian.Uint32(payload[0:4])
	idLen := int(binary.BigEndian.Uint16(payload[4:6]))
	if 6+idLen > len(payload) {
		return 0, "", nil, errors.New("invalid udp tunnel id length")
	}
	tunnelID = string(payload[6 : 6+idLen])
	data = payload[6+idLen:]
	return sessionID, tunnelID, data, nil
}

var copyBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 32*1024)
		return &b
	},
}

var udpBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, maxUDPPacketBytes)
		return &b
	},
}

func bridgeStreams(a, b net.Conn, onBytes func(tx, rx int64)) {
	var wg sync.WaitGroup
	wg.Add(2)

	copyDir := func(dst, src net.Conn, isTx bool) {
		defer wg.Done()
		bufPtr := copyBufPool.Get().(*[]byte)
		defer copyBufPool.Put(bufPtr)
		n, _ := io.CopyBuffer(dst, src, *bufPtr)
		if n > 0 && onBytes != nil {
			if isTx {
				onBytes(n, 0)
			} else {
				onBytes(0, n)
			}
		}
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = dst.Close()
		}
	}

	go copyDir(a, b, true)
	go copyDir(b, a, false)
	wg.Wait()
	_ = a.Close()
	_ = b.Close()
}

func buildClientTLSConfig(serverAddr, serverName, certFingerprint string, insecureSkipVerify bool) (*tls.Config, error) {
	sni := strings.TrimSpace(serverName)
	if sni == "" {
		if h, _, err := net.SplitHostPort(serverAddr); err == nil {
			sni = h
		}
	}
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS13,
		ServerName: sni,
	}

	pin := strings.TrimSpace(certFingerprint)
	if pin != "" {
		norm, err := config.NormalizeCertFingerprint(pin)
		if err != nil {
			return nil, err
		}
		expectedHex := strings.ReplaceAll(norm, ":", "")
		expectedBytes, err := hex.DecodeString(expectedHex)
		if err != nil || len(expectedBytes) != 32 {
			return nil, errors.New("无效的证书 SHA-256 指纹")
		}
		// Custom certificate verification using exact SHA-256 pinning (immune to MITM without CA).
		tlsCfg.InsecureSkipVerify = true
		tlsCfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("中继服务端未提供 TLS 证书")
			}
			sum := sha256.Sum256(rawCerts[0])
			if subtle.ConstantTimeCompare(sum[:], expectedBytes) != 1 {
				return fmt.Errorf("中继服务端证书指纹不匹配（收到 %s）", config.FormatCertFingerprint(sum[:]))
			}
			return nil
		}
		return tlsCfg, nil
	}

	if insecureSkipVerify {
		tlsCfg.InsecureSkipVerify = true
	}
	return tlsCfg, nil
}
