package api

import (
	"net/http"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Server) handleProfilesRoot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		state, err := s.svc.Store().LoadProfiles()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, state)
	case http.MethodPost:
		var req struct {
			Profile  config.Profile `json:"profile"`
			RawYAML  string         `json:"rawYaml"`
			Activate bool           `json:"activate"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		saved, err := s.svc.SaveProfile(r.Context(), req.Profile, req.RawYAML, req.Activate)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, saved)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleProfileItem(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/glash/profiles/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSONError(w, http.StatusNotFound, "profile id required")
		return
	}
	id := parts[0]

	if len(parts) == 1 {
		switch r.Method {
		case http.MethodDelete:
			if err := s.svc.DeleteProfile(id); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		case http.MethodPut:
			var req struct {
				Profile  config.Profile `json:"profile"`
				RawYAML  string         `json:"rawYaml"`
				Activate bool           `json:"activate"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			req.Profile.ID = id
			saved, err := s.svc.SaveProfile(r.Context(), req.Profile, req.RawYAML, req.Activate)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, saved)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	action := parts[1]
	switch action {
	case "content":
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		raw, err := s.svc.Store().ReadProfileContent(id)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "未找到配置文件内容")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"content": string(raw)})
	case "activate":
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if err := s.svc.ActivateProfile(r.Context(), id); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "refresh":
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body struct {
			Strategy config.ProxyStrategy `json:"strategy"`
		}
		_ = decodeJSON(r, &body)
		if err := s.svc.RefreshProfile(r.Context(), id, body.Strategy); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		state, _ := s.svc.Store().LoadProfiles()
		writeJSON(w, http.StatusOK, state)
	default:
		writeJSONError(w, http.StatusNotFound, "unknown profile action")
	}
}

func (s *Server) handleProfileNodeCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	items, err := s.svc.ListProfileNodeCatalog()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleRefreshActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	state, err := s.svc.Store().LoadProfiles()
	if err != nil || state.ActiveID == "" {
		writeJSONError(w, http.StatusBadRequest, "当前没有激活的订阅配置")
		return
	}
	if err := s.svc.RefreshProfile(r.Context(), state.ActiveID, ""); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/glash/snapshots")
	rest = strings.Trim(rest, "/")

	if rest == "" {
		items, err := s.svc.Store().ListSnapshots()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	}

	parts := strings.Split(rest, "/")
	id := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		content, err := s.svc.Store().ReadSnapshot(id)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "快照不存在")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "content": string(content)})
		return
	}
	if len(parts) == 2 && parts[1] == "rollback" && r.Method == http.MethodPost {
		if err := s.svc.RollbackSnapshot(r.Context(), id); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	writeJSONError(w, http.StatusNotFound, "unknown snapshot action")
}
