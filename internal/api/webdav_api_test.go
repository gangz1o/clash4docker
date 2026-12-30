package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/config"
)

func TestWebDAVAPIAuthAndSetupTokenGuards(t *testing.T) {
	t.Setenv("GLASH_SETUP_TOKEN", "setup-guard-token")

	svc, err := app.NewService(app.Options{
		ConfigDir: t.TempDir(),
		MihomoBin: "/nonexistent/mihomo",
	}, "3.9.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.Shutdown()

	srv := NewServer(svc)

	// 1. Setup WebDAV list without setupToken must return 401 when GLASH_SETUP_TOKEN is set.
	req := httptest.NewRequest(http.MethodPost, "/api/glash/setup/webdav/list", bytes.NewBufferString(`{"url":"http://127.0.0.1:1/dav"}`))
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without setup token on /setup/webdav/list, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Setup WebDAV restore without setupToken must also return 401.
	req = httptest.NewRequest(http.MethodPost, "/api/glash/setup/webdav/restore", bytes.NewBufferString(`{"url":"http://127.0.0.1:1/dav"}`))
	req.RemoteAddr = "127.0.0.1:12346"
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without setup token on /setup/webdav/restore, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 3. Initialize instance with a panel secret -> /api/glash/webdav and /setup/webdav/* require auth.
	st := config.DefaultSettings()
	st.Initialized = true
	st.Secret = "panel-admin-secret"
	if err := svc.Store().SaveSettings(st); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/glash/webdav", ""},
		{http.MethodPut, "/api/glash/webdav", `{}`},
		{http.MethodPost, "/api/glash/webdav/sync", `{"action":"auto"}`},
		{http.MethodPost, "/api/glash/setup/webdav/list", `{"url":"http://127.0.0.1:1/dav","setupToken":"setup-guard-token"}`},
		{http.MethodPost, "/api/glash/setup/webdav/restore", `{"url":"http://127.0.0.1:1/dav","setupToken":"setup-guard-token"}`},
	} {
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without auth: expected 401, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 4. Authenticated GET /api/glash/webdav succeeds and returns default config.
	req = httptest.NewRequest(http.MethodGet, "/api/glash/webdav", nil)
	req.Header.Set("Authorization", "Bearer panel-admin-secret")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on authenticated GET /api/glash/webdav, got %d (%s)", rec.Code, rec.Body.String())
	}
}
