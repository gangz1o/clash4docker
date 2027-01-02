package api

import (
	"net/http"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Server) handleProxyMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Mode             string `json:"mode"`
		CloseConnections *bool  `json:"closeConnections,omitempty"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.svc.SwitchProxyMode(r.Context(), req.Mode, req.CloseConnections)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"mode":              res.Mode,
		"persisted":         res.Persisted,
		"connectionsClosed": res.ConnectionsClosed,
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		settings, err := s.svc.Store().LoadSettings()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, settings)
	case http.MethodPut:
		var next config.Settings
		if err := decodeJSON(r, &next); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.svc.UpdateSettings(r.Context(), next); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if next.Secret != "" {
			s.auth.setSessionCookie(w, r, next.Secret)
		} else {
			s.auth.clearSessionCookie(w, r)
		}
		saved, _ := s.svc.Store().LoadSettings()
		writeJSON(w, http.StatusOK, saved)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOverrides(w http.ResponseWriter, r *http.Request) {
	profileID := strings.TrimSpace(r.URL.Query().Get("profileId"))
	switch r.Method {
	case http.MethodGet:
		ov, err := s.svc.GetOverrides(profileID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, ov)
	case http.MethodPut:
		var next config.Overrides
		if err := decodeJSON(r, &next); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.svc.UpdateScopedOverrides(r.Context(), profileID, next); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		saved, _ := s.svc.GetOverrides(profileID)
		writeJSON(w, http.StatusOK, saved)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOverridesPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Overrides config.Overrides `json:"overrides"`
		Validate  bool             `json:"validate"`
		ProfileID string           `json:"profileId,omitempty"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.svc.PreviewOverridesDetailed(r.Context(), req.ProfileID, req.Overrides, req.Validate)
	if err != nil {
		payload := map[string]any{"error": err.Error()}
		if len(res.ScriptLogs) > 0 {
			payload["scriptLogs"] = res.ScriptLogs
		}
		writeJSON(w, http.StatusBadRequest, payload)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRuntimeConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	raw, err := s.svc.Store().ReadRuntimeConfig()
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "尚未生成运行配置")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"yaml": string(raw),
	})
}
