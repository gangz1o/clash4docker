package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type tunIPCHooks struct {
	OnTrim        func()
	OnScreenState func(interactive bool)
	OnSystemDNS   func(servers []string, privateDNSHost string)
	OnShutdown    func()
}

type tunIPCServer struct {
	sockPath string
	engine   *tunEngine
	hooks    tunIPCHooks
	ln       *net.UnixListener
	closeMu  sync.Mutex
	closed   bool
}

func startTunIPCServer(sockPath string, engine *tunEngine, hooks tunIPCHooks) (*tunIPCServer, error) {
	sockPath = strings.TrimSpace(sockPath)
	if sockPath == "" {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o755); err != nil {
		return nil, fmt.Errorf("create tun socket dir: %w", err)
	}
	_ = os.Remove(sockPath)

	addr := &net.UnixAddr{Name: sockPath, Net: "unix"}
	ln, err := net.ListenUnix("unix", addr)
	if err != nil {
		return nil, fmt.Errorf("listen unix %s: %w", sockPath, err)
	}
	_ = os.Chmod(sockPath, 0o600)

	srv := &tunIPCServer{
		sockPath: sockPath,
		engine:   engine,
		hooks:    hooks,
		ln:       ln,
	}
	go srv.serve()
	log.Printf("[glash-android] TUN IPC 已监听 %s", sockPath)
	return srv, nil
}

func (s *tunIPCServer) Close() {
	if s == nil {
		return
	}
	s.closeMu.Lock()
	if s.closed {
		s.closeMu.Unlock()
		return
	}
	s.closed = true
	s.closeMu.Unlock()

	if s.ln != nil {
		_ = s.ln.Close()
	}
	_ = os.Remove(s.sockPath)
}

func (s *tunIPCServer) serve() {
	for {
		conn, err := s.ln.AcceptUnix()
		if err != nil {
			s.closeMu.Lock()
			closed := s.closed
			s.closeMu.Unlock()
			if closed || errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("[glash-android] TUN IPC accept 错误: %v", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go s.handleConn(conn)
	}
}

func (s *tunIPCServer) handleConn(conn *net.UnixConn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	buf := make([]byte, 1024)
	oob := make([]byte, syscall.CmsgSpace(4))
	n, oobn, _, _, err := conn.ReadMsgUnix(buf, oob)
	if err != nil {
		return
	}

	fds := extractReceivedFDs(oob[:oobn])
	closeExtraFDs := func(keepIdx int) {
		for i, fd := range fds {
			if i != keepIdx && fd >= 0 {
				_ = syscall.Close(fd)
			}
		}
	}

	line := strings.TrimSpace(string(buf[:n]))
	fields := strings.Fields(line)
	if len(fields) == 0 {
		closeExtraFDs(-1)
		_, _ = conn.Write([]byte("ERR empty command\n"))
		return
	}

	switch strings.ToUpper(fields[0]) {
	case "PING":
		closeExtraFDs(-1)
		_, _ = conn.Write([]byte("PONG\n"))

	case "STATUS":
		closeExtraFDs(-1)
		payload, _ := json.Marshal(s.engine.Stats())
		_, _ = conn.Write(append(payload, '\n'))

	case "DETACH":
		closeExtraFDs(-1)
		s.engine.Detach()
		_, _ = conn.Write([]byte("OK\n"))

	case "TRIM":
		closeExtraFDs(-1)
		if s.hooks.OnTrim != nil {
			s.hooks.OnTrim()
		}
		_, _ = conn.Write([]byte("OK\n"))

	case "SCREEN_STATE":
		closeExtraFDs(-1)
		if len(fields) < 2 {
			_, _ = conn.Write([]byte("ERR missing screen state\n"))
			return
		}
		interactive, ok := parseScreenStateArg(fields[1])
		if !ok {
			_, _ = conn.Write([]byte("ERR invalid screen state\n"))
			return
		}
		if s.hooks.OnScreenState != nil {
			s.hooks.OnScreenState(interactive)
		}
		_, _ = conn.Write([]byte("OK\n"))

	case "SYSTEM_DNS":
		closeExtraFDs(-1)
		var servers []string
		var privateDNSHost string
		if len(fields) >= 2 && fields[1] != "-" {
			servers = parseCSVList(fields[1])
		}
		if len(fields) >= 3 && fields[2] != "-" {
			privateDNSHost = strings.TrimSpace(fields[2])
		}
		if s.hooks.OnSystemDNS != nil {
			s.hooks.OnSystemDNS(servers, privateDNSHost)
		}
		_, _ = conn.Write([]byte("OK\n"))

	case "SHUTDOWN":
		closeExtraFDs(-1)
		_, _ = conn.Write([]byte("OK\n"))
		if s.hooks.OnShutdown != nil {
			s.hooks.OnShutdown()
		}

	case "ATTACH":
		if len(fds) == 0 || fds[0] < 0 {
			closeExtraFDs(-1)
			_, _ = conn.Write([]byte("ERR missing tun file descriptor\n"))
			return
		}
		tunFd := fds[0]
		closeExtraFDs(0)

		mtu := uint32(tunDefaultMTU)
		if len(fields) >= 2 {
			if parsed, pErr := strconv.ParseUint(fields[1], 10, 32); pErr == nil && parsed >= 576 && parsed <= 65535 {
				mtu = uint32(parsed)
			}
		}
		enableIPv6 := false
		if len(fields) >= 3 {
			v := strings.ToLower(fields[2])
			enableIPv6 = v == "1" || v == "true" || v == "yes"
		}
		dnsTarget := ""
		if len(fields) >= 4 {
			dnsTarget = fields[3]
		}

		// Attach takes ownership of tunFd and guarantees closing it once on error or Detach.
		if err := s.engine.Attach(tunFd, mtu, enableIPv6, dnsTarget); err != nil {
			_, _ = conn.Write([]byte("ERR " + err.Error() + "\n"))
			return
		}
		_, _ = conn.Write([]byte("OK\n"))

	default:
		closeExtraFDs(-1)
		_, _ = conn.Write([]byte("ERR unknown command: " + fields[0] + "\n"))
	}
}

func parseScreenStateArg(raw string) (interactive bool, ok bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0", "false", "off":
		return false, true
	case "1", "true", "on":
		return true, true
	default:
		return false, false
	}
}

func extractReceivedFDs(oob []byte) []int {
	if len(oob) == 0 {
		return nil
	}
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return nil
	}
	var out []int
	for _, msg := range msgs {
		fds, err := syscall.ParseUnixRights(&msg)
		if err != nil {
			continue
		}
		out = append(out, fds...)
	}
	return out
}
