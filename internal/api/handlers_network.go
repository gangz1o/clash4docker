package api

import (
	"net/http"
	"strings"
)

func (s *Server) handleNetworkEgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	force := isRefreshQuery(r)
	writeJSON(w, http.StatusOK, s.svc.ProbeEgress(r.Context(), force))
}

func (s *Server) handleNetworkConnectivity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	force := isRefreshQuery(r)
	writeJSON(w, http.StatusOK, s.svc.ProbeConnectivity(r.Context(), force))
}

func (s *Server) handleNetworkPurity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ip := strings.TrimSpace(r.URL.Query().Get("ip"))
	force := isRefreshQuery(r)
	writeJSON(w, http.StatusOK, s.svc.ProbePurity(r.Context(), ip, force))
}

func isRefreshQuery(r *http.Request) bool {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("refresh")))
	return v == "1" || v == "true" || v == "yes"
}
