package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
)

func TestDispatcherAndChannels(t *testing.T) {
	var hits atomic.Int32
	var lastAuth string
	var lastPayload map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		lastAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&lastPayload)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ch := config.NotifyChannel{
		ID:      "ch-1",
		Name:    "Local Hook",
		Type:    "webhook",
		Enabled: true,
		URL:     srv.URL,
		Token:   "tok-xyz",
	}

	disp := NewDispatcher(
		func() config.NotifySettings {
			return config.NotifySettings{
				Enabled:  true,
				Channels: []config.NotifyChannel{ch},
				Events:   config.NotifyEventConfig{CoreCrash: true, SubFail: false},
			}
		},
		nil,
		func(msg string) { t.Errorf("unexpected notify error: %s", msg) },
	)

	// Synchronous test send succeeds with Bearer token.
	if err := disp.TestChannel(context.Background(), ch); err != nil {
		t.Fatalf("TestChannel failed: %v", err)
	}
	if lastAuth != "Bearer tok-xyz" || lastPayload["category"] != "test" {
		t.Fatalf("unexpected webhook delivery: auth=%q payload=%+v", lastAuth, lastPayload)
	}

	// Disabled event category should be filtered out.
	disp.Emit(Event{Key: "k-sub", Category: "sub_fail", Title: "sub", Message: "m"})
	time.Sleep(80 * time.Millisecond)
	if hits.Load() != 1 {
		t.Fatalf("disabled category should not emit, hits=%d", hits.Load())
	}

	// Enabled event category with cooldown deduplicates rapid repeats.
	disp.Emit(Event{Key: "k-crash", Category: "core_crash", Title: "crash", Message: "err", Cooldown: time.Minute})
	disp.Emit(Event{Key: "k-crash", Category: "core_crash", Title: "crash", Message: "err", Cooldown: time.Minute})
	deadline := time.Now().Add(2 * time.Second)
	for hits.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(80 * time.Millisecond)
	if hits.Load() != 2 {
		t.Fatalf("expected exactly 1 deduplicated crash emit (total hits=2), got %d", hits.Load())
	}

	// Verify Feishu signature payload works cleanly against mock server.
	feishuCh := config.NotifyChannel{Name: "Feishu", Type: "feishu", Enabled: true, URL: srv.URL, Secret: "fs-sec"}
	if err := SendToChannel(context.Background(), feishuCh, Event{Title: "T", Message: "M"}, ""); err != nil {
		t.Fatalf("feishu send failed: %v", err)
	}
	if lastPayload["sign"] == "" || lastPayload["timestamp"] == "" {
		t.Fatalf("expected feishu signature fields, got %+v", lastPayload)
	}
}

func TestChannelBusinessErrorCodeDetection(t *testing.T) {
	cases := []struct {
		name string
		ch   config.NotifyChannel
		resp string
	}{
		{
			name: "wecom_errcode",
			ch:   config.NotifyChannel{Name: "WeCom", Type: "wecom"},
			resp: `{"errcode":93000,"errmsg":"invalid webhook url"}`,
		},
		{
			name: "feishu_code",
			ch:   config.NotifyChannel{Name: "Feishu", Type: "feishu"},
			resp: `{"code":19021,"msg":"sign match fail"}`,
		},
		{
			name: "telegram_ok_false",
			ch:   config.NotifyChannel{Name: "TG", Type: "telegram", Token: "123:abc", ChatID: "456"},
			resp: `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`,
		},
		{
			name: "bark_code_400",
			ch:   config.NotifyChannel{Name: "Bark", Type: "bark", Token: "devkey"},
			resp: `{"code":400,"message":"failed to get device token"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK) // Deliberately HTTP 200 with business error JSON!
				_, _ = w.Write([]byte(tc.resp))
			}))
			defer srv.Close()

			ch := tc.ch
			ch.URL = srv.URL
			if err := SendToChannel(context.Background(), ch, Event{Title: "Test", Message: "Body"}, ""); err == nil {
				t.Fatalf("expected business error for %s, got nil", tc.name)
			}
		})
	}
}
