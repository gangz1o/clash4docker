package app

import (
	"context"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/notify"
)

// notifyWebDAVConfigChanged schedules a debounced background push when auto_push_on_change is enabled.
// It is lock-safe to invoke from anywhere inside or outside applyMu.
func (s *Service) notifyWebDAVConfigChanged(reason string) {
	if s.store == nil || s.store.IsReadOnly() {
		return
	}
	cfg, err := s.store.LoadWebDAV()
	if err != nil || !cfg.Enabled || !cfg.AutoPushOnChange || strings.TrimSpace(cfg.URL) == "" {
		return
	}
	delay := time.Duration(cfg.AutoPushDebounce) * time.Second
	if delay < 5*time.Second {
		delay = 20 * time.Second
	}

	s.webdavMu.Lock()
	if s.webdavClosed {
		s.webdavMu.Unlock()
		return
	}
	if s.webdavDebounceTimer != nil {
		s.webdavDebounceTimer.Stop()
	}
	s.webdavDebounceReason = reason
	s.webdavDebounceTimer = time.AfterFunc(delay, func() {
		s.runDebouncedWebDAVPush()
	})
	s.webdavMu.Unlock()
}

func (s *Service) cancelWebDAVDebounce() {
	s.webdavMu.Lock()
	if s.webdavDebounceTimer != nil {
		s.webdavDebounceTimer.Stop()
		s.webdavDebounceTimer = nil
	}
	s.webdavMu.Unlock()
}

func (s *Service) stopWebDAVWorker() {
	s.webdavMu.Lock()
	s.webdavClosed = true
	if s.webdavDebounceTimer != nil {
		s.webdavDebounceTimer.Stop()
		s.webdavDebounceTimer = nil
	}
	s.webdavMu.Unlock()
}

func (s *Service) runDebouncedWebDAVPush() {
	if s.store.IsReadOnly() {
		return
	}
	cfg, err := s.store.LoadWebDAV()
	if err != nil || !cfg.Enabled || !cfg.AutoPushOnChange || strings.TrimSpace(cfg.URL) == "" {
		return
	}
	// Lightweight metadata-only pre-check avoids reading large subscription YAMLs if scope hash didn't change.
	if localMeta, err := s.exportPortableMetadata(); err == nil {
		localHash := ComputePortableHash(localMeta, cfg.Scope)
		if cfg.State.LastSyncedHash != "" && localHash == cfg.State.LastSyncedHash {
			return
		}
	}

	ctx, cancel := context.WithTimeout(s.baseCtx, 90*time.Second)
	defer cancel()
	res, err := s.SyncWebDAV(ctx, "push")
	if err != nil {
		s.audit.Warn("webdav", "变更自动推送 WebDAV 失败: "+err.Error())
		return
	}
	if res.Action == "conflict" {
		s.emitWebDAVFailure("WebDAV 自动推送遇到冲突", res.Message)
	}
}

func (s *Service) runScheduledWebDAVSync() {
	if s.store.IsReadOnly() {
		return
	}
	cfg, err := s.store.LoadWebDAV()
	if err != nil || !cfg.Enabled || strings.TrimSpace(cfg.URL) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(s.baseCtx, 2*time.Minute)
	defer cancel()
	if _, err := s.SyncWebDAV(ctx, "auto"); err != nil {
		s.audit.Warn("webdav", "定时 WebDAV 同步失败: "+err.Error())
	}
}

func (s *Service) runScheduledWebDAVBackup() {
	cfg, err := s.store.LoadWebDAV()
	if err != nil || !cfg.Enabled || strings.TrimSpace(cfg.URL) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(s.baseCtx, 2*time.Minute)
	defer cancel()
	if _, err := s.CreateWebDAVBackup(ctx); err != nil {
		s.audit.Warn("webdav", "定时 WebDAV 备份失败: "+err.Error())
	}
}

func (s *Service) recordWebDAVSyncError(cfg config.WebDAVConfig, err error) {
	if err == nil {
		return
	}
	s.updateWebDAVState(cfg.URL, cfg.RemoteDir, func(st *config.WebDAVSyncState) {
		st.LastSyncError = err.Error()
	})
	s.audit.Error("webdav", "WebDAV 同步失败: "+err.Error())
	s.emitWebDAVFailure("WebDAV 云端同步失败", err.Error())
}

func (s *Service) recordWebDAVBackupError(cfg config.WebDAVConfig, err error) {
	if err == nil {
		return
	}
	s.updateWebDAVState(cfg.URL, cfg.RemoteDir, func(st *config.WebDAVSyncState) {
		st.LastBackupError = err.Error()
	})
	s.audit.Error("webdav", "WebDAV 备份失败: "+err.Error())
	s.emitWebDAVFailure("WebDAV 云端备份失败", err.Error())
}

func (s *Service) emitWebDAVFailure(title, message string) {
	if s.notifier == nil {
		return
	}
	s.notifier.Emit(notify.Event{
		Key:      "webdav-fail:" + title,
		Category: "webdav_fail",
		Level:    "error",
		Title:    title,
		Message:  message,
		Cooldown: 10 * time.Minute,
	})
}
