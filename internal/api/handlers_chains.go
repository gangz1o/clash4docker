package api

import (
	"net/http"

	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Server) handleInventoryChains(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.svc.GetChains()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost, http.MethodPut:
		var req config.ProxyChain
		if err := decodeJSON(r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		items, err := s.svc.UpsertChain(r.Context(), req)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		inv, _ := s.svc.GetInventory()
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "inventory": inv})
	case http.MethodDelete:
		var req struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		items, err := s.svc.DeleteChain(r.Context(), req.ID)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		inv, _ := s.svc.GetInventory()
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "inventory": inv})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleInventoryChainToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	items, err := s.svc.ToggleChain(r.Context(), req.ID, req.Enabled)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	inv, _ := s.svc.GetInventory()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "inventory": inv})
}
