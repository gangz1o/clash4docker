package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Server) handleWebDAV(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		probe := r.URL.Query().Get("probe") == "1" || strings.EqualFold(r.URL.Query().Get("probe"), "true")
		rep, err := s.svc.GetWebDAVStatus(r.Context(), probe)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rep)
	case http.MethodPut:
		var req config.WebDAVConfig
		if err := decodeJSON(r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		rep, err := s.svc.SaveWebDAVConfig(r.Context(), req)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rep)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleWebDAVTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req config.WebDAVConfig
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.svc.TestWebDAVConnection(r.Context(), req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleWebDAVSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.svc.SyncWebDAV(r.Context(), req.Action)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleWebDAVBackups(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cat, err := s.svc.ListWebDAVBackups(r.Context())
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, cat)
	case http.MethodPost:
		item, err := s.svc.CreateWebDAVBackup(r.Context())
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodDelete:
		var req struct {
			Path string `json:"path"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.svc.DeleteWebDAVBackup(r.Context(), req.Path); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleWebDAVRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Path           string `json:"path"`
		Mode           string `json:"mode"`
		EncryptionPass string `json:"encryptionPass,omitempty"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.svc.RestoreWebDAVBackup(r.Context(), req.Path, req.Mode, req.EncryptionPass); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if secret := strings.TrimSpace(s.svc.ActiveSecret()); secret != "" {
		s.auth.setSessionCookie(w, r, secret)
	}
	writeJSON(w, http.StatusOK, s.svc.GetOverview())
}

func (s *Server) handleSetupWebDAVList(w http.ResponseWriter, r *http.Request) {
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
		app.SetupWebDAVRequest
		SetupToken string `json:"setupToken"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !initialized && !s.verifySetupToken(w, r, req.SetupToken) {
		return
	}
	cat, err := s.svc.ListSetupWebDAVCatalog(r.Context(), req.SetupWebDAVRequest)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

func (s *Server) handleSetupWebDAVRestore(w http.ResponseWriter, r *http.Request) {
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
		app.SetupWebDAVRequest
		SetupToken string `json:"setupToken"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !initialized && !s.verifySetupToken(w, r, req.SetupToken) {
		return
	}
	if err := s.svc.RestoreSetupWebDAV(r.Context(), req.SetupWebDAVRequest, !initialized); err != nil {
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
