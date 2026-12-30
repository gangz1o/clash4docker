package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/plugins"
	"github.com/gangz1o/clash4docker/internal/webdav"
)

// BuildBundleSummary computes human-readable item counts for UI comparison cards.
func BuildBundleSummary(b BackupBundle) webdav.BundleSummary {
	rules := len(b.Overrides.PrependRules)
	ruleSets := len(b.Overrides.RuleSets)
	chains := len(b.Overrides.Chains)
	for _, pov := range b.ProfileOverrides {
		rules += len(pov.PrependRules)
		ruleSets += len(pov.RuleSets)
		chains += len(pov.Chains)
	}
	asCount := 0
	if b.AutoSwitch != nil {
		asCount = len(b.AutoSwitch.Policies)
	}
	pluginCount := 0
	if b.Plugins != nil {
		pluginCount = len(b.Plugins.Installed)
	}
	return webdav.BundleSummary{
		ProfileCount:    len(b.Profiles.Items),
		RuleCount:       rules,
		RuleSetCount:    ruleSets,
		ChainCount:      chains,
		AutoSwitchCount: asCount,
		PluginCount:     pluginCount,
	}
}

type canonicalProfile struct {
	ID            string               `json:"id"`
	Name          string               `json:"name"`
	Type          config.ProfileType   `json:"type"`
	URL           string               `json:"url,omitempty"`
	Cron          string               `json:"cron,omitempty"`
	UserAgent     string               `json:"userAgent,omitempty"`
	ProxyStrategy config.ProxyStrategy `json:"proxyStrategy,omitempty"`
	ExternalProxy string               `json:"externalProxy,omitempty"`
	SourceIDs     []string             `json:"sourceIds,omitempty"`
	SourceFormat  string               `json:"sourceFormat,omitempty"`
	OverrideMode  string               `json:"overrideMode,omitempty"`
	WebPageURL    string               `json:"webPageUrl,omitempty"`
}

// ComputePortableHash produces a deterministic SHA-256 digest of the modules enabled in scope.
// Volatile runtime metadata (subscription UpdatedAt/UserInfo/LastStatus/SizeBytes, Geodata.LastUpdatedAt)
// is intentionally excluded so background refreshes never trigger spurious sync conflicts.
func ComputePortableHash(b BackupBundle, scope config.WebDAVSyncScope) string {
	doc := map[string]any{}

	if scope.Profiles {
		items := make([]canonicalProfile, 0, len(b.Profiles.Items))
		localContentIDs := map[string]bool{}
		for _, p := range b.Profiles.Items {
			items = append(items, canonicalProfile{
				ID:            p.ID,
				Name:          p.Name,
				Type:          p.Type,
				URL:           strings.TrimSpace(p.URL),
				Cron:          strings.TrimSpace(p.Cron),
				UserAgent:     strings.TrimSpace(p.UserAgent),
				ProxyStrategy: p.ProxyStrategy,
				ExternalProxy: strings.TrimSpace(p.ExternalProxy),
				SourceIDs:     p.SourceIDs,
				SourceFormat:  p.SourceFormat,
				OverrideMode:  p.OverrideMode,
				WebPageURL:    strings.TrimSpace(p.WebPageURL),
			})
			if p.Type != config.ProfileTypeSubscription || strings.TrimSpace(p.URL) == "" {
				localContentIDs[p.ID] = true
			}
		}
		// Include raw content for local/node profiles only (subscription cache refreshes do not count as config edits).
		localContents := map[string]string{}
		for id, raw := range b.ProfileContents {
			if localContentIDs[id] && raw != "" {
				localContents[id] = raw
			}
		}
		doc["profiles"] = map[string]any{
			"activeId":  b.Profiles.ActiveID,
			"items":     items,
			"contents":  localContents,
			"overrides": b.ProfileOverrides,
		}
	}

	if scope.Overrides {
		doc["overrides"] = b.Overrides
	}

	if scope.AutoSwitch {
		if b.AutoSwitch != nil {
			doc["autoSwitch"] = b.AutoSwitch
		} else {
			doc["autoSwitch"] = config.AutoSwitchConfig{Policies: []config.AutoSwitchPolicy{}}
		}
	}

	if scope.ProxyIcons {
		if b.ProxyIcons != nil {
			doc["proxyIcons"] = b.ProxyIcons
		} else {
			doc["proxyIcons"] = map[string]string{}
		}
	}

	if scope.Plugins {
		if b.Plugins != nil {
			doc["plugins"] = normalizePluginBackupForHash(b.Plugins)
		} else {
			doc["plugins"] = plugins.BackupState{}
		}
	}

	if scope.DNSAndSniffer {
		doc["dnsAndSniffer"] = map[string]any{
			"dns":                            b.Settings.DNS,
			"sniffer":                        b.Settings.Sniffer,
			"smart":                          b.Settings.Smart,
			"geodataCron":                    strings.TrimSpace(b.Settings.Geodata.AutoUpdateCron),
			"geodataMirror":                  strings.TrimSpace(b.Settings.Geodata.GithubMirror),
			"forceUnifiedDelayAndTcpConcurr": b.Settings.ForceUnifiedDelayAndTCPConcurr,
		}
	}

	if scope.Notify {
		doc["notify"] = b.Settings.Notify
	}

	if scope.GeneralAndPorts {
		doc["generalAndPorts"] = map[string]any{
			"general":        b.Settings.General,
			"ports":          b.Settings.Ports,
			"authentication": b.Settings.Authentication,
		}
	}

	if scope.TUNAndHome {
		var homeVal config.HomeGatewayConfig
		if b.Home != nil {
			homeVal = *b.Home
		} else {
			homeVal = config.DefaultHomeGatewayConfig()
		}
		devices := b.Devices
		if devices == nil {
			devices = []config.DeviceAlias{}
		}
		doc["tunAndHome"] = map[string]any{
			"tun":     b.Settings.TUN,
			"home":    homeVal,
			"devices": devices,
		}
	}

	if scope.SecurityAndMCP {
		doc["securityAndMcp"] = map[string]any{
			"secret":         b.Settings.Secret,
			"mcp":            b.Settings.MCP,
			"remoteBackends": b.Settings.RemoteBackends,
			"autoUpdate":     b.Settings.AutoUpdate,
		}
	}

	raw, _ := json.Marshal(doc)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func normalizePluginBackupForHash(b *plugins.BackupState) plugins.BackupState {
	cp := plugins.BackupState{
		Repos:            append([]plugins.RepoConfig{}, b.Repos...),
		StatsURL:         b.StatsURL,
		TelemetryEnabled: b.TelemetryEnabled,
		Installed:        append([]plugins.BackupInstalledItem{}, b.Installed...),
	}
	sort.Slice(cp.Installed, func(i, j int) bool {
		if cp.Installed[i].Order != cp.Installed[j].Order {
			return cp.Installed[i].Order < cp.Installed[j].Order
		}
		return cp.Installed[i].ID < cp.Installed[j].ID
	})
	return cp
}

// FilterBundleByScope constructs a portable BackupBundle containing ONLY the modules enabled in scope.
// Host-specific secrets (e.g. panel secret, Home Gateway private keys, MCP token) are omitted unless explicitly opted in.
func FilterBundleByScope(full BackupBundle, scope config.WebDAVSyncScope) BackupBundle {
	out := BackupBundle{
		SchemaVersion: 2,
		ExportedAt:    full.ExportedAt,
		Settings:      config.DefaultSettings(),
		Profiles:      config.ProfilesState{Items: []config.Profile{}},
		Overrides:     config.DefaultOverrides(),
	}

	if scope.Profiles {
		out.Profiles = full.Profiles
		out.ProfileContents = full.ProfileContents
		out.ProfileOverrides = full.ProfileOverrides
	}
	if scope.Overrides {
		out.Overrides = full.Overrides
	}
	if scope.AutoSwitch {
		out.AutoSwitch = full.AutoSwitch
	}
	if scope.ProxyIcons {
		out.ProxyIcons = full.ProxyIcons
	}
	if scope.Plugins {
		out.Plugins = full.Plugins
	}
	if scope.DNSAndSniffer {
		out.Settings.DNS = full.Settings.DNS
		out.Settings.Sniffer = full.Settings.Sniffer
		out.Settings.Smart = full.Settings.Smart
		out.Settings.Geodata.AutoUpdateCron = full.Settings.Geodata.AutoUpdateCron
		out.Settings.Geodata.GithubMirror = full.Settings.Geodata.GithubMirror
		out.Settings.ForceUnifiedDelayAndTCPConcurr = full.Settings.ForceUnifiedDelayAndTCPConcurr
	}
	if scope.Notify {
		out.Settings.Notify = full.Settings.Notify
	}
	if scope.GeneralAndPorts {
		out.Settings.General = full.Settings.General
		out.Settings.Ports = full.Settings.Ports
		out.Settings.Authentication = full.Settings.Authentication
	}
	if scope.TUNAndHome {
		out.Settings.TUN = full.Settings.TUN
		out.Home = full.Home
		out.Devices = full.Devices
	}
	if scope.SecurityAndMCP {
		out.Settings.Secret = full.Settings.Secret
		out.Settings.MCP = full.Settings.MCP
		out.Settings.RemoteBackends = full.Settings.RemoteBackends
		out.Settings.AutoUpdate = full.Settings.AutoUpdate
	}
	return out
}

// MergeBundleByScope overlays ONLY the scope-selected sections from incoming onto local,
// preserving all unselected host-specific settings on the local device.
func MergeBundleByScope(local BackupBundle, incoming BackupBundle, scope config.WebDAVSyncScope) BackupBundle {
	out := local
	out.SchemaVersion = 2

	if scope.Profiles {
		out.Profiles = incoming.Profiles
		mergedContents := map[string]string{}
		for _, p := range incoming.Profiles.Items {
			if raw, ok := incoming.ProfileContents[p.ID]; ok && raw != "" {
				mergedContents[p.ID] = raw
			} else if p.Type != config.ProfileTypeComposite {
				if localRaw, ok := local.ProfileContents[p.ID]; ok && localRaw != "" {
					// Fallback to local cached copy if remote metadata had no cached body.
					mergedContents[p.ID] = localRaw
				}
			}
		}
		out.ProfileContents = mergedContents

		mergedProfOv := map[string]config.Overrides{}
		for _, p := range incoming.Profiles.Items {
			if pov, ok := incoming.ProfileOverrides[p.ID]; ok {
				mergedProfOv[p.ID] = pov
			}
		}
		out.ProfileOverrides = mergedProfOv
	}

	if scope.Overrides {
		out.Overrides = incoming.Overrides
	}

	if scope.AutoSwitch {
		if incoming.AutoSwitch != nil {
			cp := *incoming.AutoSwitch
			out.AutoSwitch = &cp
		} else {
			empty := config.AutoSwitchConfig{Policies: []config.AutoSwitchPolicy{}}
			out.AutoSwitch = &empty
		}
	}

	if scope.ProxyIcons {
		if incoming.ProxyIcons != nil {
			cp := make(map[string]string, len(incoming.ProxyIcons))
			for k, v := range incoming.ProxyIcons {
				cp[k] = v
			}
			out.ProxyIcons = cp
		} else {
			out.ProxyIcons = map[string]string{}
		}
	}

	if scope.Plugins && incoming.Plugins != nil {
		out.Plugins = incoming.Plugins
	}

	if scope.DNSAndSniffer {
		out.Settings.DNS = incoming.Settings.DNS
		out.Settings.Sniffer = incoming.Settings.Sniffer
		out.Settings.Smart = incoming.Settings.Smart
		out.Settings.Geodata.AutoUpdateCron = incoming.Settings.Geodata.AutoUpdateCron
		out.Settings.Geodata.GithubMirror = incoming.Settings.Geodata.GithubMirror
		out.Settings.ForceUnifiedDelayAndTCPConcurr = incoming.Settings.ForceUnifiedDelayAndTCPConcurr
	}

	if scope.Notify {
		out.Settings.Notify = incoming.Settings.Notify
	}

	if scope.GeneralAndPorts {
		out.Settings.General = incoming.Settings.General
		out.Settings.Ports = incoming.Settings.Ports
		out.Settings.Authentication = incoming.Settings.Authentication
	}

	if scope.TUNAndHome {
		out.Settings.TUN = incoming.Settings.TUN
		if incoming.Home != nil {
			cp := config.CloneHomeGatewayConfig(*incoming.Home)
			out.Home = &cp
		}
		if incoming.Devices != nil {
			out.Devices = append([]config.DeviceAlias{}, incoming.Devices...)
		}
	}

	if scope.SecurityAndMCP {
		out.Settings.Secret = incoming.Settings.Secret
		out.Settings.MCP = incoming.Settings.MCP
		out.Settings.RemoteBackends = append([]config.RemoteBackend{}, incoming.Settings.RemoteBackends...)
		out.Settings.AutoUpdate = incoming.Settings.AutoUpdate
	}

	// Never overwrite host bootstrap state flags during scoped sync.
	out.Settings.Initialized = local.Settings.Initialized
	out.Settings.LegacyEnvImported = local.Settings.LegacyEnvImported
	return out
}
