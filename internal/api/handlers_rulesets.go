package api

import (
	"net/http"
	"strconv"

	"github.com/gangz1o/clash4docker/internal/rulesets"
)

func (s *Server) handleRuleSetSources(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sources": rulesets.Sources(),
	})
}

func (s *Server) handleRuleSetBrowse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	source := q.Get("source")
	query := q.Get("q")
	refresh := q.Get("refresh") == "true"
	limit, _ := strconv.Atoi(q.Get("limit"))

	res, err := s.svc.BrowseRuleSets(r.Context(), source, query, refresh, limit)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRuleSetPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	rawURL := r.URL.Query().Get("url")
	content, totalLines, err := s.svc.PreviewRuleSet(r.Context(), rawURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"content":    content,
		"totalLines": totalLines,
	})
}

func (s *Server) handleRuleProviderInspect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	name := q.Get("name")
	query := q.Get("q")
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	res, err := s.svc.InspectRuleProvider(r.Context(), name, query, offset, limit)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRuleProviderSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	query := q.Get("q")
	samples, _ := strconv.Atoi(q.Get("samples"))

	res, err := s.svc.SearchRuleProviders(r.Context(), query, samples)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
