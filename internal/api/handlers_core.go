package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gangz1o/clash4docker/internal/app"
)

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	rep := s.svc.HealthCheck()
	status := http.StatusOK
	if !rep.Healthy {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, rep)
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	st := s.svc.GetAuthStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"authEnabled":        st.AuthEnabled,
		"authenticated":      s.auth.isAuthenticated(r),
		"initialized":        st.Initialized,
		"mode":               st.Mode,
		"readOnly":           st.ReadOnly,
		"version":            st.Version,
		"setupTokenRequired": !st.Initialized && s.auth.setupTokenRequired(),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if ok, retryAfter := s.auth.allowLoginAttempt(r); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		writeJSONError(w, http.StatusTooManyRequests, fmt.Sprintf("登录失败次数过多，请在 %d 秒后重试", retryAfter))
		return
	}
	var body struct {
		Secret string `json:"secret"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	expected := s.svc.ActiveSecret()
	if expected != "" && !constantTimeEqual(body.Secret, expected) {
		s.auth.recordLoginFailure(r)
		writeJSONError(w, http.StatusUnauthorized, "访问密钥不正确")
		return
	}
	s.auth.resetLoginFailures(r)
	if expected != "" {
		s.auth.setSessionCookie(w, r, expected)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.auth.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) allowSetupRequest(w http.ResponseWriter, r *http.Request) bool {
	if !s.auth.setupTokenRequired() {
		return true
	}
	if ok, retryAfter := s.auth.allowSetupAttempt(r); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		writeJSONError(w, http.StatusTooManyRequests, fmt.Sprintf("初始化口令尝试失败次数过多，请在 %d 秒后重试", retryAfter))
		return false
	}
	return true
}

func (s *Server) verifySetupToken(w http.ResponseWriter, r *http.Request, bodyToken string) bool {
	if !s.auth.setupTokenRequired() {
		return true
	}
	tok := strings.TrimSpace(bodyToken)
	if tok == "" {
		tok = strings.TrimSpace(r.Header.Get("X-Glash-Setup-Token"))
	}
	if !s.auth.validateSetupToken(tok) {
		s.auth.recordSetupFailure(r)
		writeJSONError(w, http.StatusUnauthorized, "初始化口令（GLASH_SETUP_TOKEN）无效")
		return false
	}
	s.auth.resetSetupFailures(r)
	return true
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	initialized := s.svc.GetAuthStatus().Initialized
	// Only allow unauthenticated setup when app is still in initial setup mode.
	if initialized && !s.auth.isAuthenticated(r) {
		writeJSONError(w, http.StatusUnauthorized, "系统已初始化，请先登录")
		return
	}
	if !initialized && !s.allowSetupRequest(w, r) {
		return
	}
	var req struct {
		app.SetupRequest
		SetupToken string `json:"setupToken"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !initialized && !s.verifySetupToken(w, r, req.SetupToken) {
		return
	}
	var err error
	if !initialized {
		err = s.svc.CompleteInitialSetup(r.Context(), req.SetupRequest)
	} else {
		err = s.svc.CompleteSetup(r.Context(), req.SetupRequest)
	}
	if err != nil {
		if errors.Is(err, app.ErrAlreadyInitialized) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Secret) != "" {
		s.auth.setSessionCookie(w, r, strings.TrimSpace(req.Secret))
	}
	writeJSON(w, http.StatusOK, s.svc.GetOverview())
}

func (s *Server) handleSetupRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	initialized := s.svc.GetAuthStatus().Initialized
	if initialized && !s.auth.isAuthenticated(r) {
		writeJSONError(w, http.StatusUnauthorized, "系统已初始化，请先登录")
		return
	}
	if !initialized && !s.allowSetupRequest(w, r) {
		return
	}
	var req struct {
		Bundle     app.BackupBundle `json:"bundle"`
		SetupToken string           `json:"setupToken"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !initialized && !s.verifySetupToken(w, r, req.SetupToken) {
		return
	}
	var err error
	if !initialized {
		err = s.svc.ImportSetupBackup(r.Context(), req.Bundle)
	} else {
		err = s.svc.ImportBackup(r.Context(), req.Bundle)
	}
	if err != nil {
		if errors.Is(err, app.ErrAlreadyInitialized) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if secret := strings.TrimSpace(s.svc.ActiveSecret()); secret != "" {
		s.auth.setSessionCookie(w, r, secret)
	}
	writeJSON(w, http.StatusOK, s.svc.GetOverview())
}

func (s *Server) handleOverview(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.GetOverview())
}

func (s *Server) handleUIIcons(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		icons, err := s.svc.GetProxyIcons()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"icons": icons})
	case http.MethodPut:
		var body struct {
			Name string `json:"name"`
			Icon string `json:"icon"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		icons, err := s.svc.SetProxyIcon(body.Name, body.Icon)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"icons": icons})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 250 {
			limit = parsed
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": s.svc.Audit().List(limit),
	})
}

func (s *Server) handleStartMihomo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := s.svc.StartMihomo(r.Context()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetOverview())
}

func (s *Server) handleStopMihomo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := s.svc.StopMihomo(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetOverview())
}

func (s *Server) handleRestartMihomo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := s.svc.RestartMihomo(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetOverview())
}

func (s *Server) handleUpdateGeodata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := s.svc.UpdateGeodata(r.Context()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetOverview())
}

func (s *Server) handleUpdateSmartModel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := s.svc.UpdateSmartModel(r.Context()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.svc.GetOverview())
}

func (s *Server) handleCheckCoreUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
	info, err := s.svc.CheckCoreUpdate(r.Context(), force)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleUpgradeCore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	res, err := s.svc.UpgradeCore(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCheckAppUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
	info, err := s.svc.CheckAppUpdate(r.Context(), force)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleUpgradeApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	res, err := s.svc.UpgradeApp(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTriggerWatchtower(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	res, err := s.svc.TriggerWatchtowerUpdate(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		bundle, err := s.svc.ExportBackup()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="glash-backup.json"`)
		writeJSON(w, http.StatusOK, bundle)
	case http.MethodPost:
		var bundle app.BackupBundle
		if err := decodeJSON(r, &bundle); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.svc.ImportBackup(r.Context(), bundle); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, s.svc.GetOverview())
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 16*1024*1024))
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
