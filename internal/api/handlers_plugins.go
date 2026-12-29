package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gangz1o/clash4docker/internal/plugins"
)

func (s *Server) handlePluginMarket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	res, err := s.svc.BrowsePluginMarket(
		r.Context(),
		q.Get("q"),
		q.Get("label"),
		q.Get("repo"),
		q.Get("sort"),
		q.Get("refresh") == "true",
	)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePluginMarketDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	res, err := s.svc.GetPluginMarketDetail(r.Context(), q.Get("repo"), q.Get("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePluginAlliance(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	repos, err := s.svc.GetPluginAllianceRepos(r.Context(), r.URL.Query().Get("refresh") == "true")
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"repos": []plugins.AllianceRepoEntry{},
			"error": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"repos": repos})
}

func (s *Server) handlePluginIcon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	raw, ct, err := s.svc.ServePluginIcon(r.Context(), q.Get("id"), q.Get("repoUrl"), q.Get("branch"), q.Get("path"))
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	// Sandbox CSP prevents script execution if an SVG icon is opened directly.
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handlePluginRepos(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		st, err := s.svc.GetPluginRepos()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"repos":            st.Repos,
			"statsUrl":         st.StatsURL,
			"telemetryEnabled": st.IsTelemetryEnabled(),
		})
	case http.MethodPut:
		var body struct {
			Repos            []plugins.RepoConfig `json:"repos"`
			StatsURL         *string              `json:"statsUrl"`
			TelemetryEnabled *bool                `json:"telemetryEnabled"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		effectiveStatsURL := ""
		if body.StatsURL != nil {
			effectiveStatsURL = *body.StatsURL
		} else if cur, err := s.svc.GetPluginRepos(); err == nil {
			effectiveStatsURL = cur.StatsURL
		}
		st, err := s.svc.UpdatePluginRepos(body.Repos, effectiveStatsURL, body.TelemetryEnabled)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"repos":            st.Repos,
			"statsUrl":         st.StatsURL,
			"telemetryEnabled": st.IsTelemetryEnabled(),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handlePluginsInstalled(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	checkUpdates := r.URL.Query().Get("checkUpdates") == "true"
	items, err := s.svc.ListInstalledPlugins(r.Context(), checkUpdates)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handlePluginInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		RepoID             string   `json:"repoId"`
		PluginID           string   `json:"pluginId"`
		GrantedPermissions []string `json:"grantedPermissions"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	inst, err := s.svc.InstallPlugin(r.Context(), body.RepoID, body.PluginID, body.GrantedPermissions)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plugin": inst})
}

func (s *Server) handlePluginOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.svc.ReorderPlugins(r.Context(), body.IDs); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePluginItem(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/glash/plugins/installed/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSONError(w, http.StatusNotFound, "missing plugin id")
		return
	}
	pluginID := parts[0]
	sub := ""
	if len(parts) > 1 {
		sub = parts[1]
	}

	switch sub {
	case "":
		switch r.Method {
		case http.MethodGet:
			readme, src, err := s.svc.GetInstalledPluginDetail(pluginID)
			if err != nil {
				writeJSONError(w, http.StatusNotFound, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"readme": readme, "source": src})
		case http.MethodDelete:
			if err := s.svc.UninstallPlugin(r.Context(), pluginID); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}

	case "config":
		if r.Method != http.MethodPut {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body struct {
			Enabled            bool           `json:"enabled"`
			Settings           map[string]any `json:"settings"`
			Cron               string         `json:"cron"`
			GrantedPermissions []string       `json:"grantedPermissions"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if r.URL.Query().Get("dryRun") == "true" {
			preview, err := s.svc.PreviewPluginConfig(r.Context(), pluginID, body.Enabled, body.Settings, body.GrantedPermissions)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"error":      err.Error(),
					"scriptLogs": preview.ScriptLogs,
				})
				return
			}
			writeJSON(w, http.StatusOK, preview)
			return
		}
		inst, err := s.svc.UpdatePluginConfig(r.Context(), pluginID, body.Enabled, body.Settings, body.Cron, body.GrantedPermissions)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"plugin": inst})

	case "upgrade":
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body struct {
			ApprovedNewPermissions []string `json:"approvedNewPermissions"`
		}
		_ = decodeJSON(r, &body)
		inst, err := s.svc.UpgradePlugin(r.Context(), pluginID, body.ApprovedNewPermissions)
		if err != nil {
			var permErr *plugins.PermissionUpgradeError
			if errors.As(err, &permErr) {
				writeJSON(w, http.StatusConflict, map[string]any{
					"error":          permErr.Error(),
					"code":           "PERMISSION_UPGRADE_REQUIRED",
					"newVersion":     permErr.NewVersion,
					"newPermissions": permErr.NewPermissions,
				})
				return
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"plugin": inst})

	case "action":
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body struct {
			ActionID string         `json:"actionId"`
			Payload  map[string]any `json:"payload"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := s.svc.ExecutePluginAction(r.Context(), pluginID, body.ActionID, body.Payload)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":      err.Error(),
				"durationMs": res.DurationMs,
				"logs":       res.Logs,
			})
			return
		}
		writeJSON(w, http.StatusOK, res)

	case "view":
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		spec, err := s.svc.GetPluginView(r.Context(), pluginID)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, spec)

	case "logs":
		switch r.Method {
		case http.MethodGet:
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			entries, err := s.svc.GetPluginLogs(pluginID, limit)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": entries})
		case http.MethodDelete:
			if err := s.svc.ClearPluginLogs(pluginID); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}

	default:
		writeJSONError(w, http.StatusNotFound, "unknown plugin endpoint")
	}
}
