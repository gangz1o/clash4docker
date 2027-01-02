package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const closeConnectionsTimeout = 3 * time.Second

// ModeSwitchResult reports the outcome of a proxy mode switch operation.
type ModeSwitchResult struct {
	Mode              string `json:"mode"`
	Persisted         bool   `json:"persisted"`
	ConnectionsClosed bool   `json:"connectionsClosed"`
}

// SwitchProxyMode updates Mihomo's global proxy mode (rule / global / direct), persists it
// to settings.yaml and runtime config.yaml when writable (surviving reloads and subscription
// refreshes), and optionally closes existing connections so keep-alive sessions immediately
// follow the new routing mode.
func (s *Service) SwitchProxyMode(ctx context.Context, mode string, closeConnections *bool) (ModeSwitchResult, error) {
	normalized := strings.ToLower(strings.TrimSpace(mode))
	if normalized != "rule" && normalized != "global" && normalized != "direct" {
		return ModeSwitchResult{}, errors.New("运行模式仅支持 rule、global 或 direct")
	}

	persisted, shouldClose, running, err := s.applyProxyModeLocked(ctx, normalized, closeConnections)
	if err != nil {
		return ModeSwitchResult{}, err
	}

	// Perform best-effort DELETE /connections outside applyMu with a tight timeout
	// so a slow kernel never blocks unrelated control-plane operations.
	closed := false
	if shouldClose && running {
		closed = s.closeConnectionsBestEffort(ctx, "mode")
	}

	if persisted {
		s.notifyWebDAVConfigChanged("settings")
		if closed {
			s.audit.Info("mode", fmt.Sprintf("已切换运行模式为 %s（已持久化并断开旧连接）", normalized))
		} else {
			s.audit.Info("mode", fmt.Sprintf("已切换运行模式为 %s（已持久化）", normalized))
		}
	} else {
		if closed {
			s.audit.Info("mode", fmt.Sprintf("已切换运行模式为 %s（只读模式，仅当前内核会话生效并已断开旧连接）", normalized))
		} else {
			s.audit.Info("mode", fmt.Sprintf("已切换运行模式为 %s（只读模式，仅当前内核会话生效）", normalized))
		}
	}

	return ModeSwitchResult{
		Mode:              normalized,
		Persisted:         persisted,
		ConnectionsClosed: closed,
	}, nil
}

func (s *Service) applyProxyModeLocked(
	ctx context.Context,
	normalized string,
	closeConnections *bool,
) (persisted bool, shouldClose bool, running bool, err error) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	running = s.supervisor != nil && s.supervisor.Status().Running

	if s.store.IsReadOnly() {
		if !running {
			return false, false, false, errors.New("Mihomo 内核未运行")
		}
		if err := s.supervisor.Client().PatchConfig(ctx, map[string]any{"mode": normalized}); err != nil {
			return false, false, running, err
		}
		shouldClose = true
		if closeConnections != nil {
			shouldClose = *closeConnections
		}
		return false, shouldClose, running, nil
	}

	prev, err := s.store.LoadSettings()
	if err != nil {
		return false, false, running, fmt.Errorf("读取系统设置失败: %w", err)
	}
	next := prev
	next.General.Mode = normalized
	if err := s.store.SaveSettings(next); err != nil {
		return false, false, running, err
	}

	profiles, _ := s.store.LoadProfiles()
	if profiles.ActiveID != "" {
		var patch map[string]any
		if running {
			patch = map[string]any{"mode": normalized}
		}
		if err := s.compileWriteAndPatchActiveLocked(ctx, patch, "切换代理运行模式"); err != nil {
			if running {
				s.audit.Warn("mode", "轻量切换模式失败，降级为完整热重载: "+err.Error())
				if reloadErr := s.compileAndApplyActiveLocked(ctx, "切换代理运行模式", false); reloadErr != nil {
					_ = s.store.SaveSettings(prev)
					return false, false, running, reloadErr
				}
			} else {
				_ = s.store.SaveSettings(prev)
				return false, false, running, err
			}
		}
	} else if running {
		if err := s.supervisor.Client().PatchConfig(ctx, map[string]any{"mode": normalized}); err != nil {
			_ = s.store.SaveSettings(prev)
			return false, false, running, err
		}
	}

	shouldClose = next.General.ShouldCloseConnectionsOnModeSwitch()
	if closeConnections != nil {
		shouldClose = *closeConnections
	}
	return true, shouldClose, running, nil
}

func (s *Service) closeConnectionsBestEffort(ctx context.Context, auditCategory string) bool {
	if s.supervisor == nil {
		return false
	}
	closeCtx, cancel := context.WithTimeout(ctx, closeConnectionsTimeout)
	defer cancel()
	if err := s.supervisor.Client().CloseAllConnections(closeCtx); err != nil {
		s.audit.Warn(auditCategory, "切换运行模式后断开现有连接失败: "+err.Error())
		return false
	}
	return true
}
