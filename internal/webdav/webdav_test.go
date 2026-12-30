package webdav

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
)

func TestSealAndOpenPlainAndEncrypted(t *testing.T) {
	payload := []byte(`{"schemaVersion":2,"profiles":{"activeId":"p1","items":[{"id":"p1","name":"机场A"}]}}`)

	// Plain gzip round-trip
	sealed, enc, err := Seal(payload, "")
	if err != nil {
		t.Fatalf("Seal plain failed: %v", err)
	}
	if enc || IsEncrypted(sealed) {
		t.Fatalf("expected unencrypted payload")
	}
	opened, wasEnc, err := Open(sealed, "")
	if err != nil {
		t.Fatalf("Open plain failed: %v", err)
	}
	if wasEnc || !bytes.Equal(opened, payload) {
		t.Fatalf("plain round-trip mismatch: wasEnc=%v got=%s", wasEnc, string(opened))
	}

	// Raw uncompressed JSON compatibility
	rawOpen, wasEnc, err := Open(payload, "")
	if err != nil || wasEnc || !bytes.Equal(rawOpen, payload) {
		t.Fatalf("raw JSON open failed: err=%v wasEnc=%v", err, wasEnc)
	}

	// Encrypted AES-256-GCM round-trip
	enc1, isEnc1, err := Seal(payload, "my-strong-passphrase")
	if err != nil || !isEnc1 || !IsEncrypted(enc1) {
		t.Fatalf("Seal encrypted failed: err=%v isEnc=%v", err, isEnc1)
	}
	enc2, _, err := Seal(payload, "my-strong-passphrase")
	if err != nil {
		t.Fatalf("Seal encrypted second failed: %v", err)
	}
	if bytes.Equal(enc1, enc2) {
		t.Fatalf("expected unique random salt/nonce per Seal call")
	}

	// Missing passphrase
	if _, _, err := Open(enc1, ""); !errors.Is(err, ErrPassphraseRequired) {
		t.Fatalf("expected ErrPassphraseRequired, got %v", err)
	}
	// Wrong passphrase
	if _, _, err := Open(enc1, "wrong-pass"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase, got %v", err)
	}
	// Tampered ciphertext
	tampered := append([]byte(nil), enc1...)
	tampered[len(tampered)-1] ^= 0xff
	if _, _, err := Open(tampered, "my-strong-passphrase"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase on tampered ciphertext, got %v", err)
	}
	// Valid decrypt
	plainOut, wasEnc, err := Open(enc1, "my-strong-passphrase")
	if err != nil || !wasEnc || !bytes.Equal(plainOut, payload) {
		t.Fatalf("encrypted round-trip failed: err=%v wasEnc=%v got=%s", err, wasEnc, string(plainOut))
	}
}

type memDAVServer struct {
	mu       sync.Mutex
	user     string
	pass     string
	dirs     map[string]bool
	files    map[string][]byte
	modTimes map[string]time.Time
}

func newMemDAVServer(user, pass string) (*httptest.Server, *memDAVServer) {
	m := &memDAVServer{
		user:     user,
		pass:     pass,
		dirs:     map[string]bool{"/": true, "/dav": true},
		files:    map[string][]byte{},
		modTimes: map[string]time.Time{},
	}
	srv := httptest.NewServer(http.HandlerFunc(m.serveHTTP))
	return srv, m
}

func (m *memDAVServer) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if m.user != "" || m.pass != "" {
		u, p, ok := r.BasicAuth()
		if !ok || u != m.user || p != m.pass {
			w.Header().Set("WWW-Authenticate", `Basic realm="dav"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	}

	clean := path.Clean(r.URL.Path)
	m.mu.Lock()
	defer m.mu.Unlock()

	switch r.Method {
	case "MKCOL":
		if m.dirs[clean] {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		parent := path.Dir(clean)
		if !m.dirs[parent] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		m.dirs[clean] = true
		w.WriteHeader(http.StatusCreated)

	case http.MethodPut:
		parent := path.Dir(clean)
		if !m.dirs[parent] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		body, _ := io.ReadAll(r.Body)
		m.files[clean] = body
		m.modTimes[clean] = time.Now().UTC()
		w.WriteHeader(http.StatusCreated)

	case http.MethodGet:
		data, ok := m.files[clean]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)

	case http.MethodDelete:
		if strings.HasSuffix(r.URL.Path, "/") && m.dirs[clean] {
			delete(m.dirs, clean)
			prefix := clean + "/"
			for k := range m.files {
				if strings.HasPrefix(k, prefix) {
					delete(m.files, k)
					delete(m.modTimes, k)
				}
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if _, ok := m.files[clean]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(m.files, clean)
		delete(m.modTimes, clean)
		w.WriteHeader(http.StatusNoContent)

	case "PROPFIND":
		if !m.dirs[clean] {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		depth := r.Header.Get("Depth")
		var buf strings.Builder
		buf.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`)
		buf.WriteString(fmt.Sprintf(`<D:response><D:href>%s/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, clean))
		if depth != "0" {
			keys := make([]string, 0, len(m.files))
			for k := range m.files {
				if path.Dir(k) == clean {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			for _, k := range keys {
				mt := m.modTimes[k].Format(http.TimeFormat)
				buf.WriteString(fmt.Sprintf(`<D:response><D:href>%s</D:href><D:propstat><D:prop><D:resourcetype/><D:getcontentlength>%d</D:getcontentlength><D:getlastmodified>%s</D:getlastmodified></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, k, len(m.files[k]), mt))
			}
		}
		buf.WriteString(`</D:multistatus>`)
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = w.Write([]byte(buf.String()))

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func TestClientCRUDAndAuth(t *testing.T) {
	srv, _ := newMemDAVServer("alice", "app-secret")
	defer srv.Close()

	// Wrong credentials must fail with clear 401 message.
	badClient, err := NewClient(ClientOptions{
		BaseURL:   srv.URL + "/dav",
		Username:  "alice",
		Password:  "wrong",
		RemoteDir: "/glash",
		ProxyMode: config.WebDAVProxyDirect,
	})
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	if err := badClient.TestConnection(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 error, got %v", err)
	}

	client, err := NewClient(ClientOptions{
		BaseURL:   srv.URL + "/dav",
		Username:  "alice",
		Password:  "app-secret",
		RemoteDir: "/glash",
		ProxyMode: config.WebDAVProxyDirect,
	})
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	ctx := context.Background()
	if err := client.TestConnection(ctx); err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}

	// Path traversal must be rejected.
	if _, err := client.Get(ctx, "../etc/passwd"); err == nil {
		t.Fatalf("expected path traversal error")
	}

	// Missing file returns ErrNotFound.
	if _, err := client.Get(ctx, "sync/manifest.json"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	// Put, Get, List, Delete lifecycle.
	if err := client.Put(ctx, "backups/glash-backup-mac-20261230-120000.glash.gz", []byte("hello-dav"), "application/gzip"); err != nil {
		t.Fatalf("Put failed: %v", err)
	}
	got, err := client.Get(ctx, "backups/glash-backup-mac-20261230-120000.glash.gz")
	if err != nil || string(got) != "hello-dav" {
		t.Fatalf("Get mismatch: err=%v got=%q", err, string(got))
	}
	entries, err := client.List(ctx, "backups")
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name != "glash-backup-mac-20261230-120000.glash.gz" || entries[0].Size != 9 {
		t.Fatalf("unexpected List entries: %+v", entries)
	}
	if err := client.Delete(ctx, "backups/glash-backup-mac-20261230-120000.glash.gz"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := client.Get(ctx, "backups/glash-backup-mac-20261230-120000.glash.gz"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	// DeleteDir sends trailing slash and removes directory cleanly.
	if err := client.Put(ctx, "tmp-sub/a.txt", []byte("ok"), "text/plain"); err != nil {
		t.Fatalf("Put tmp-sub failed: %v", err)
	}
	if err := client.DeleteDir(ctx, "tmp-sub"); err != nil {
		t.Fatalf("DeleteDir failed: %v", err)
	}
	if _, err := client.Get(ctx, "tmp-sub/a.txt"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after DeleteDir, got %v", err)
	}
	client.Close()
}
