package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRawSocketHealthcheck(t *testing.T) {
	healthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"healthy":true}`))
	}))
	defer healthySrv.Close()

	t.Setenv("GLASH_LISTEN", strings.TrimPrefix(healthySrv.URL, "http://"))
	if code := runHealthcheck(); code != 0 {
		t.Fatalf("expected exit 0 for healthy server, got %d", code)
	}

	unhealthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"healthy":false}`))
	}))
	defer unhealthySrv.Close()

	t.Setenv("GLASH_LISTEN", strings.TrimPrefix(unhealthySrv.URL, "http://"))
	if code := runHealthcheck(); code == 0 {
		t.Fatal("expected non-zero exit for 503 server")
	}

	if !isHealthcheckInvocation([]string{"--healthcheck"}) || !isHealthcheckInvocation([]string{"-healthcheck"}) {
		t.Fatal("expected isHealthcheckInvocation to detect healthcheck flag")
	}
	if isHealthcheckInvocation([]string{"--other"}) {
		t.Fatal("unexpected true for unrelated flag")
	}

	if !isVersionInvocation([]string{"--version"}) || !isVersionInvocation([]string{"-version"}) || !isVersionInvocation([]string{"-v"}) {
		t.Fatal("expected isVersionInvocation to detect version flags")
	}
	if isVersionInvocation([]string{"--healthcheck"}) {
		t.Fatal("unexpected true for non-version flag")
	}
}
