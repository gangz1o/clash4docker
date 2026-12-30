package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	sessionCookieName    = "glash_session"
	loginWindowDuration  = 5 * time.Minute
	maxLoginFailuresInIP = 10
)

type cachedCookieDigest struct {
	secret string
	digest string
}

type authManager struct {
	signingKey     []byte
	getSecret      func() string
	setupToken     string
	trustedProxies []netip.Prefix
	cookieCache    atomic.Pointer[cachedCookieDigest]

	failMu sync.Mutex
	fails  map[string][]time.Time
}

func newAuthManager(signingKey []byte, getSecret func() string) *authManager {
	if len(signingKey) < 32 {
		signingKey = make([]byte, 32)
		_, _ = rand.Read(signingKey)
	}
	return &authManager{
		signingKey:     signingKey,
		getSecret:      getSecret,
		setupToken:     strings.TrimSpace(os.Getenv("GLASH_SETUP_TOKEN")),
		trustedProxies: parseTrustedProxies(os.Getenv("GLASH_TRUSTED_PROXIES")),
		fails:          map[string][]time.Time{},
	}
}

func parseTrustedProxies(raw string) []netip.Prefix {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if pfx, err := netip.ParsePrefix(p); err == nil {
			out = append(out, pfx)
			continue
		}
		if addr, err := netip.ParseAddr(p); err == nil {
			a := addr.Unmap()
			bits := 32
			if a.Is6() {
				bits = 128
			}
			out = append(out, netip.PrefixFrom(a, bits))
		}
	}
	return out
}

func (a *authManager) isTrustedProxy(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	u := addr.Unmap()
	if u.IsLoopback() || u.IsPrivate() || u.IsLinkLocalUnicast() {
		return true
	}
	for _, pfx := range a.trustedProxies {
		if pfx.Contains(u) {
			return true
		}
	}
	return false
}

func (a *authManager) setupTokenRequired() bool {
	return a.setupToken != ""
}

func (a *authManager) validateSetupToken(token string) bool {
	if a.setupToken == "" {
		return true
	}
	return constantTimeEqual(strings.TrimSpace(token), a.setupToken)
}

func (a *authManager) allowLoginAttempt(r *http.Request) (allowed bool, retryAfterSec int) {
	return a.allowScopedAttempt("login", r)
}

func (a *authManager) recordLoginFailure(r *http.Request) {
	a.recordScopedFailure("login", r)
}

func (a *authManager) resetLoginFailures(r *http.Request) {
	a.resetScopedFailures("login", r)
}

func (a *authManager) allowSetupAttempt(r *http.Request) (allowed bool, retryAfterSec int) {
	return a.allowScopedAttempt("setup", r)
}

func (a *authManager) recordSetupFailure(r *http.Request) {
	a.recordScopedFailure("setup", r)
}

func (a *authManager) resetSetupFailures(r *http.Request) {
	a.resetScopedFailures("setup", r)
}

func (a *authManager) scopedKey(scope string, r *http.Request) string {
	return scope + ":" + a.clientIP(r)
}

func (a *authManager) allowScopedAttempt(scope string, r *http.Request) (allowed bool, retryAfterSec int) {
	key := a.scopedKey(scope, r)
	now := time.Now()
	cutoff := now.Add(-loginWindowDuration)

	a.failMu.Lock()
	defer a.failMu.Unlock()

	list := a.fails[key]
	kept := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) == 0 {
		delete(a.fails, key)
		return true, 0
	}
	a.fails[key] = kept
	if len(kept) >= maxLoginFailuresInIP {
		wait := int(kept[0].Add(loginWindowDuration).Sub(now).Seconds()) + 1
		if wait < 1 {
			wait = 1
		}
		return false, wait
	}
	return true, 0
}

func (a *authManager) recordScopedFailure(scope string, r *http.Request) {
	key := a.scopedKey(scope, r)
	now := time.Now()
	cutoff := now.Add(-loginWindowDuration)

	a.failMu.Lock()
	defer a.failMu.Unlock()
	if len(a.fails) > 2048 {
		// Prune only expired entries instead of wiping the entire table.
		for k, list := range a.fails {
			kept := list[:0]
			for _, ts := range list {
				if ts.After(cutoff) {
					kept = append(kept, ts)
				}
			}
			if len(kept) == 0 {
				delete(a.fails, k)
			} else {
				a.fails[k] = kept
			}
		}
		// If still above hard cap under distributed flood, evict non-locked entries first.
		if len(a.fails) >= 4096 {
			for k, list := range a.fails {
				if len(list) < maxLoginFailuresInIP {
					delete(a.fails, k)
					if len(a.fails) <= 2048 {
						break
					}
				}
			}
		}
		// Enforce absolute hard cap (4096) even when all tracked entries are locked by evicting oldest entry.
		if _, exists := a.fails[key]; !exists && len(a.fails) >= 4096 {
			var (
				oldestKey string
				oldestTS  time.Time
				found     bool
			)
			for k, list := range a.fails {
				var ts time.Time
				if len(list) > 0 {
					ts = list[len(list)-1]
				}
				if !found || ts.Before(oldestTS) {
					oldestKey = k
					oldestTS = ts
					found = true
				}
			}
			if found {
				delete(a.fails, oldestKey)
			}
		}
	}
	a.fails[key] = append(a.fails[key], now)
}

func (a *authManager) resetScopedFailures(scope string, r *http.Request) {
	key := a.scopedKey(scope, r)
	a.failMu.Lock()
	delete(a.fails, key)
	a.failMu.Unlock()
}

func (a *authManager) isAuthenticated(r *http.Request) bool {
	secret := a.getSecret()
	if secret == "" {
		return true
	}

	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		token := strings.TrimPrefix(authHeader, "Bearer ")
		if constantTimeEqual(token, secret) {
			return true
		}
	}

	if qToken := r.URL.Query().Get("token"); qToken != "" {
		if constantTimeEqual(qToken, secret) {
			return true
		}
	}

	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		expected := a.expectedCookieValue(secret)
		if constantTimeEqual(c.Value, expected) {
			return true
		}
	}
	return false
}

func (a *authManager) setSessionCookie(w http.ResponseWriter, r *http.Request, secret string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    a.expectedCookieValue(secret),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		MaxAge:   86400 * 30,
	})
}

func (a *authManager) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r != nil && (r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")),
		MaxAge:   -1,
	})
}

func (a *authManager) expectedCookieValue(secret string) string {
	if cached := a.cookieCache.Load(); cached != nil && cached.secret == secret {
		return cached.digest
	}
	mac := hmac.New(sha256.New, a.signingKey)
	_, _ = mac.Write([]byte("glash-session:"))
	_, _ = mac.Write([]byte(secret))
	digest := hex.EncodeToString(mac.Sum(nil))
	a.cookieCache.Store(&cachedCookieDigest{secret: secret, digest: digest})
	return digest
}

func (a *authManager) clientIP(r *http.Request) string {
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(remoteHost); err == nil && h != "" {
		remoteHost = h
	}
	remoteAddr, err := netip.ParseAddr(remoteHost)
	if err != nil || !a.isTrustedProxy(remoteAddr) {
		return remoteHost
	}

	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		// Walk right-to-left and pick the rightmost untrusted IP so clients cannot spoof earlier hops.
		var leftmostValid string
		for i := len(parts) - 1; i >= 0; i-- {
			cand := strings.TrimSpace(parts[i])
			if cand == "" {
				continue
			}
			addr, parseErr := netip.ParseAddr(cand)
			if parseErr != nil {
				continue
			}
			u := addr.Unmap()
			leftmostValid = u.String()
			if !a.isTrustedProxy(u) {
				return u.String()
			}
		}
		if leftmostValid != "" {
			return leftmostValid
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if addr, parseErr := netip.ParseAddr(xri); parseErr == nil {
			return addr.Unmap().String()
		}
	}
	return remoteAddr.Unmap().String()
}

func constantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
