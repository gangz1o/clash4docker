package api

import (
	"net/http"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Server) handleAutoSwitchStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	st, err := s.svc.GetAutoSwitchStatus()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleAutoSwitchPoliciesRoot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var policy config.AutoSwitchPolicy
	if err := decodeJSON(r, &policy); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, st, err := s.svc.SaveAutoSwitchPolicy(r.Context(), policy)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"policy": saved,
		"status": st,
	})
}

func (s *Server) handleAutoSwitchPolicyItem(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/glash/autoswitch/policies/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少策略 ID")
		return
	}
	policyID := parts[0]

	if len(parts) == 2 && parts[1] == "run" {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		dryRun := r.URL.Query().Get("dryRun") == "1" || strings.EqualFold(r.URL.Query().Get("dryRun"), "true")
		res, err := s.svc.RunAutoSwitchPolicy(r.Context(), policyID, dryRun)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
		return
	}

	if len(parts) == 1 && r.Method == http.MethodDelete {
		st, err := s.svc.DeleteAutoSwitchPolicy(r.Context(), policyID)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
		return
	}

	writeJSONError(w, http.StatusNotFound, "endpoint not found")
}
