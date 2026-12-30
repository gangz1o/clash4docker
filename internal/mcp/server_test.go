package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/config"
)

func TestSessionStoreCapAndExpiry(t *testing.T) {
	store := newSessionStore()
	ids := make([]string, 0, maxSessions+5)
	for i := 0; i < maxSessions+5; i++ {
		ids = append(ids, store.create("2025-03-26", "client"))
	}
	if got := store.count(); got != maxSessions {
		t.Fatalf("expected session store capped at %d, got %d", maxSessions, got)
	}
	// Latest session must remain valid.
	latest := ids[len(ids)-1]
	if !store.touch(latest) {
		t.Fatalf("expected latest session %s to be valid", latest)
	}
	// Simulate TTL expiry.
	store.mu.Lock()
	store.sessions[latest].lastSeen = time.Now().Add(-sessionTTL - time.Minute)
	store.mu.Unlock()
	if store.touch(latest) {
		t.Fatal("expected expired session to fail touch()")
	}
}

func TestRedactURLAndNegotiateProtocol(t *testing.T) {
	if got := redactURL("https://sub.example.com/api/v1/client?token=secret123"); got != "https://sub.example.com/***" {
		t.Fatalf("unexpected redacted URL: %q", got)
	}
	if got := redactURL("https://sub.example.com"); got != "https://sub.example.com" {
		t.Fatalf("unexpected host-only URL: %q", got)
	}
	if got := redactURL("not a url"); got != "[redacted]" {
		t.Fatalf("unexpected invalid URL redaction: %q", got)
	}
	if got := negotiateProtocolVersion("2025-06-18"); got != "2025-06-18" {
		t.Fatalf("expected 2025-06-18, got %q", got)
	}
	if got := negotiateProtocolVersion("1999-01-01"); got != defaultProtocolVersion {
		t.Fatalf("expected fallback %q, got %q", defaultProtocolVersion, got)
	}
}

func TestMCPBatchAndPanicRecovery(t *testing.T) {
	cfgDir := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo",
	}, "3.8.0-test")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	defer svc.Shutdown()

	srv := NewServer(svc)
	// Register a panicking test tool to verify executeToolSafely returns JSON-RPC -32603 instead of crashing.
	srv.registerTool(registeredTool{
		def:          ToolDef{Name: "test_panic_tool", InputSchema: map[string]any{"type": "object"}},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			panic("boom")
		},
	})

	// 1. Mixed batch: 1 notification + 1 ping + 1 panicking tool call.
	batchBody, _ := json.Marshal([]map[string]any{
		{"jsonrpc": "2.0", "method": "notifications/initialized"},
		{"jsonrpc": "2.0", "id": 1, "method": "ping"},
		{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": "test_panic_tool"}},
	})
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(batchBody))
	rec := httptest.NewRecorder()
	srv.HandleHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for batch, got %d: %s", rec.Code, rec.Body.String())
	}
	var resps []rpcResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resps); err != nil {
		t.Fatalf("decode batch response: %v (%s)", err, rec.Body.String())
	}
	if len(resps) != 2 {
		t.Fatalf("expected 2 responses (notification skipped), got %d", len(resps))
	}
	if resps[1].Error == nil || resps[1].Error.Code != errCodeInternalError {
		t.Fatalf("expected JSON-RPC -32603 on tool panic, got %+v", resps[1])
	}

	// 2. Notification-only batch returns 202 Accepted.
	notifBatch, _ := json.Marshal([]map[string]any{
		{"jsonrpc": "2.0", "method": "notifications/initialized"},
	})
	req2 := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(notifBatch))
	rec2 := httptest.NewRecorder()
	srv.HandleHTTP(rec2, req2)
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for notification-only batch, got %d", rec2.Code)
	}

	// 3. Oversized batch (>32) rejected cleanly with 400.
	huge := make([]map[string]any, 35)
	for i := range huge {
		huge[i] = map[string]any{"jsonrpc": "2.0", "id": i, "method": "ping"}
	}
	hugeBody, _ := json.Marshal(huge)
	req3 := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(hugeBody))
	rec3 := httptest.NewRecorder()
	srv.HandleHTTP(rec3, req3)
	if rec3.Code != http.StatusBadRequest || !strings.Contains(rec3.Body.String(), "batch size") {
		t.Fatalf("expected 400 for oversized batch, got %d %s", rec3.Code, rec3.Body.String())
	}
}
