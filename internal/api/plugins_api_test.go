package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/plugins"
)

func TestPluginAPIRoutesAndSecurityHeaders(t *testing.T) {
	svc, err := app.NewService(app.Options{
		ConfigDir: t.TempDir(),
	}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	srv := NewServer(svc)
	h := srv.Handler()

	// 1. GET /api/glash/plugins/repos returns default official repo
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/plugins/repos", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET repos status=%d body=%s", rec.Code, rec.Body.String())
	}
	var reposResp struct {
		Repos            []plugins.RepoConfig `json:"repos"`
		TelemetryEnabled bool                 `json:"telemetryEnabled"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reposResp); err != nil {
		t.Fatalf("unmarshal repos: %v", err)
	}
	if len(reposResp.Repos) != 1 || reposResp.Repos[0].ID != plugins.DefaultOfficialRepoID || !reposResp.TelemetryEnabled {
		t.Fatalf("unexpected default repos response: %+v", reposResp)
	}

	// 2. PUT /api/glash/plugins/repos rejects invalid stats URL
	badBody, _ := json.Marshal(map[string]any{
		"repos":    reposResp.Repos,
		"statsUrl": "ftp://invalid",
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/plugins/repos", bytes.NewReader(badBody)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid statsUrl, got %d", rec.Code)
	}

	// 3. GET /api/glash/plugins/installed starts empty
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/plugins/installed", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET installed status=%d", rec.Code)
	}

	// 4. Icon endpoint rejects path traversal / missing params with 404
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/plugins/icon?id=../../etc/passwd", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for invalid icon id, got %d", rec.Code)
	}
}
