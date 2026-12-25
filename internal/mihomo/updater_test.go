package mihomo

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeAndCompareVersions(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"Mihomo Meta v1.19.33 linux amd64 with go1.24.0", "v1.19.33"},
		{"Meta v1.19.33", "v1.19.33"},
		{"1.19.34", "v1.19.34"},
		{"v1.20.0-alpha.1", "v1.20.0-alpha.1"},
		{"Mihomo Meta alpha-a1b2c3d linux arm64", "alpha-a1b2c3d"},
	}
	for _, tc := range cases {
		if got := NormalizeVersion(tc.raw); got != tc.want {
			t.Errorf("NormalizeVersion(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	cmpCases := []struct {
		a, b    string
		wantCmp int
		wantOK  bool
	}{
		{"v1.19.9", "v1.19.10", -1, true},
		{"v1.19.33", "v1.19.33", 0, true},
		{"v1.20.0", "v1.19.99", 1, true},
		{"v1.19.34-rc.1", "v1.19.34", -1, true},
		{"v1.19.34", "v1.19.34-rc.1", 1, true},
		{"alpha-a1b2c3", "v1.19.34", 0, false},
	}
	for _, tc := range cmpCases {
		gotCmp, gotOK := CompareVersions(tc.a, tc.b)
		if gotCmp != tc.wantCmp || gotOK != tc.wantOK {
			t.Errorf("CompareVersions(%q, %q) = (%d, %v), want (%d, %v)", tc.a, tc.b, gotCmp, gotOK, tc.wantCmp, tc.wantOK)
		}
	}
}

func TestCheckLatestReleaseAPIAndFallback(t *testing.T) {
	origAPI := githubAPILatestURL
	origWeb := githubWebLatestURL
	origDL := githubDownloadBaseURL
	t.Cleanup(func() {
		githubAPILatestURL = origAPI
		githubWebLatestURL = origWeb
		githubDownloadBaseURL = origDL
	})

	// 1. Happy path via GitHub API.
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v1.19.35",
			"html_url":     "https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.35",
			"body":         "Bug fixes and performance improvements",
			"published_at": "2026-12-20T10:00:00Z",
			"assets": []map[string]any{
				{
					"name":                 "mihomo-linux-amd64-compatible-v1.19.35.gz",
					"browser_download_url": "https://example.invalid/mihomo-linux-amd64-compatible-v1.19.35.gz",
					"size":                 12345678,
					"digest":               "sha256:deadbeef",
				},
			},
		})
	}))
	defer apiSrv.Close()

	githubAPILatestURL = apiSrv.URL
	rel, err := CheckLatestRelease(context.Background(), apiSrv.Client(), "linux", "amd64")
	if err != nil {
		t.Fatalf("CheckLatestRelease via API failed: %v", err)
	}
	if rel.TagName != "v1.19.35" || rel.CheckSource != "github-api" {
		t.Fatalf("unexpected release info: %+v", rel)
	}
	if rel.AssetName != "mihomo-linux-amd64-compatible-v1.19.35.gz" || rel.SHA256 != "deadbeef" {
		t.Fatalf("unexpected asset match: %+v", rel)
	}

	// 2. Fallback to redirect when GitHub API returns 403 rate limit.
	rateLimitedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Location", "https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.36")
		w.WriteHeader(http.StatusFound)
	}))
	defer rateLimitedSrv.Close()

	githubAPILatestURL = rateLimitedSrv.URL + "/api"
	githubWebLatestURL = rateLimitedSrv.URL + "/web"
	githubDownloadBaseURL = "https://github.com/MetaCubeX/mihomo/releases/download"

	rel2, err := CheckLatestRelease(context.Background(), rateLimitedSrv.Client(), "linux", "arm64")
	if err != nil {
		t.Fatalf("CheckLatestRelease via redirect fallback failed: %v", err)
	}
	if rel2.TagName != "v1.19.36" || rel2.CheckSource != "github-redirect" {
		t.Fatalf("unexpected fallback release info: %+v", rel2)
	}
	wantAsset := "mihomo-linux-arm64-v1.19.36.gz"
	if rel2.AssetName != wantAsset || rel2.DownloadURL != "https://github.com/MetaCubeX/mihomo/releases/download/v1.19.36/"+wantAsset {
		t.Fatalf("unexpected fallback asset: %+v", rel2)
	}
}

func TestDownloadAndExtractGzipAndProbeVersion(t *testing.T) {
	script := []byte("#!/bin/sh\necho 'Mihomo Meta v1.19.99 linux amd64 with go1.24.0'\n")
	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	if _, err := gzw.Write(script); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	archive := gzBuf.Bytes()
	sum := sha256.Sum256(archive)
	wantHash := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(archive)
	}))
	defer srv.Close()

	destDir := filepath.Join(t.TempDir(), "bin")

	// Mismatched SHA256 must fail.
	if _, err := DownloadAndExtractGzip(context.Background(), srv.Client(), srv.URL, "00000000", destDir); err == nil {
		t.Fatal("expected SHA256 mismatch error")
	}

	// Valid SHA256 extracts an executable binary whose -v output can be probed.
	tmpPath, err := DownloadAndExtractGzip(context.Background(), srv.Client(), srv.URL, wantHash, destDir)
	if err != nil {
		t.Fatalf("DownloadAndExtractGzip failed: %v", err)
	}
	defer os.Remove(tmpPath)

	ver := ProbeBinaryVersion(context.Background(), tmpPath)
	if ver != "v1.19.99" {
		t.Fatalf("ProbeBinaryVersion() = %q, want v1.19.99", ver)
	}
}
