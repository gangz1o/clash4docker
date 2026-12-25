package api

import (
	"net/http"
)

func (s *Server) handleInventory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	inv, err := s.svc.GetInventory()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleInventoryProxy(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost, http.MethodPut:
		var req struct {
			OriginalName string   `json:"originalName"`
			YAML         string   `json:"yaml"`
			AddToGroups  []string `json:"addToGroups"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.svc.UpsertProxy(r.Context(), req.OriginalName, req.YAML, req.AddToGroups); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		inv, _ := s.svc.GetInventory()
		writeJSON(w, http.StatusOK, inv)
	case http.MethodDelete:
		var req struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.svc.DeleteProxy(r.Context(), req.Name); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		inv, _ := s.svc.GetInventory()
		writeJSON(w, http.StatusOK, inv)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleInventoryProxyReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.svc.ResetProxyOverride(r.Context(), req.Name); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	inv, _ := s.svc.GetInventory()
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleInventoryGroup(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost, http.MethodPut:
		var req struct {
			OriginalName string `json:"originalName"`
			YAML         string `json:"yaml"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.svc.UpsertGroup(r.Context(), req.OriginalName, req.YAML); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		inv, _ := s.svc.GetInventory()
		writeJSON(w, http.StatusOK, inv)
	case http.MethodDelete:
		var req struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.svc.DeleteGroup(r.Context(), req.Name); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		inv, _ := s.svc.GetInventory()
		writeJSON(w, http.StatusOK, inv)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleInventoryGroupReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.svc.ResetGroupOverride(r.Context(), req.Name); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	inv, _ := s.svc.GetInventory()
	writeJSON(w, http.StatusOK, inv)
}
