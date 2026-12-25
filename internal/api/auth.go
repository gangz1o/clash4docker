package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

const sessionCookieName = "glash_session"

type authManager struct {
	signingKey []byte
	getSecret  func() string
}

func newAuthManager(getSecret func() string) *authManager {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &authManager{
		signingKey: key,
		getSecret:  getSecret,
	}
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

func (a *authManager) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (a *authManager) expectedCookieValue(secret string) string {
	mac := hmac.New(sha256.New, a.signingKey)
	_, _ = mac.Write([]byte("glash-session:" + secret))
	return hex.EncodeToString(mac.Sum(nil))
}

func constantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
