package app

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestLocalHTTPProxyURLAndPACRealPorts(t *testing.T) {
	cfgDir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.2.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	// No config.yaml yet -> localHTTPProxyURL returns "".
	if got := svc.localHTTPProxyURL(); got != "" {
		t.Fatalf("expected empty proxy URL without config.yaml, got %q", got)
	}

	// Only mixed-port configured -> MUST return 7892, NOT dead 7890!
	_ = svc.store.WriteRuntimeConfig([]byte("mixed-port: 7892\nproxies:\n  - name: p1\n    type: socks5\n    server: 1.1.1.1\n    port: 1080\n"))
	if got := svc.localHTTPProxyURL(); got != "http://127.0.0.1:7892" {
		t.Fatalf("expected http://127.0.0.1:7892 for mixed-port only config, got %q", got)
	}
	pac, err := svc.GeneratePAC("192.168.1.5:9090")
	if err != nil {
		t.Fatalf("GeneratePAC failed: %v", err)
	}
	if !strings.Contains(pac, `return "PROXY 192.168.1.5:7892; SOCKS5 192.168.1.5:7892; DIRECT";`) {
		t.Fatalf("unexpected PAC for mixed-port only config:\n%s", pac)
	}

	// Only socks-port configured -> returns socks5://127.0.0.1:10808, and PAC emits only SOCKS5 + DIRECT.
	_ = svc.store.WriteRuntimeConfig([]byte("socks-port: 10808\nproxies:\n  - name: p1\n    type: socks5\n    server: 1.1.1.1\n    port: 1080\n"))
	if got := svc.localHTTPProxyURL(); got != "socks5://127.0.0.1:10808" {
		t.Fatalf("expected socks5://127.0.0.1:10808, got %q", got)
	}
	pac2, err := svc.GeneratePAC("router.lan")
	if err != nil {
		t.Fatalf("GeneratePAC socks-only failed: %v", err)
	}
	if !strings.Contains(pac2, `return "SOCKS5 router.lan:10808; DIRECT";`) || strings.Contains(pac2, ":0") {
		t.Fatalf("unexpected PAC for socks-only config:\n%s", pac2)
	}

	// PAC injection rejected.
	if _, err := svc.GeneratePAC(`evil.com:1"; return "PROXY evil:1";//`); err == nil {
		t.Fatal("expected JS injection PAC host to be rejected")
	}
}

func TestUpsertProxyIncrementalGroupMembershipAndRename(t *testing.T) {
	cfgDir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.2.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	baseYAML := []byte(`
mixed-port: 7892
proxies:
  - name: Sub-Node-1
    type: socks5
    server: 1.1.1.1
    port: 1080
proxy-groups:
  - name: Main
    type: select
    proxies:
      - Sub-Node-1
rules:
  - MATCH,Main
`)
	_ = svc.store.WriteRuntimeConfig(baseYAML)

	// Add custom node into group Main: must use GroupMemberAdds, NOT freeze Main into GroupPatches!
	err = svc.UpsertProxy(context.Background(), "", "name: Custom-A\ntype: socks5\nserver: 2.2.2.2\nport: 1080\n", []string{"Main"})
	if err != nil {
		t.Fatalf("UpsertProxy add failed: %v", err)
	}
	ov, _ := svc.store.LoadOverrides()
	if _, frozen := ov.GroupPatches["Main"]; frozen {
		t.Fatalf("UpsertProxy must NOT freeze whole group Main into GroupPatches: %+v", ov.GroupPatches)
	}
	if len(ov.GroupMemberAdds["Main"]) != 1 || ov.GroupMemberAdds["Main"][0] != "Custom-A" {
		t.Fatalf("expected incremental GroupMemberAdds[Main]=[Custom-A], got %+v", ov.GroupMemberAdds)
	}

	// Rename Custom-A -> Custom-B: membership in Main must follow!
	err = svc.UpsertProxy(context.Background(), "Custom-A", "name: Custom-B\ntype: socks5\nserver: 2.2.2.2\nport: 1080\n", nil)
	if err != nil {
		t.Fatalf("UpsertProxy rename failed: %v", err)
	}
	ov2, _ := svc.store.LoadOverrides()
	if len(ov2.GroupMemberAdds["Main"]) != 1 || ov2.GroupMemberAdds["Main"][0] != "Custom-B" {
		t.Fatalf("expected renamed member Custom-B in GroupMemberAdds[Main], got %+v", ov2.GroupMemberAdds)
	}
}

func TestUpdateSettingsPreservesGeodataLastUpdatedAt(t *testing.T) {
	cfgDir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.8.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	updatedAt := time.Date(2026, 12, 30, 14, 30, 0, 0, time.UTC)
	st, err := svc.store.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings failed: %v", err)
	}
	st.Geodata.LastUpdatedAt = updatedAt
	if err := svc.store.SaveSettings(st); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	// Simulate frontend saving settings with zero/stale Geodata.LastUpdatedAt (e.g. omitted by omitzero).
	next := st
	next.Geodata.LastUpdatedAt = time.Time{}
	next.Geodata.AutoUpdateCron = "0 3 * * 0"
	if err := svc.UpdateSettings(context.Background(), next); err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}

	got, err := svc.store.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after update failed: %v", err)
	}
	if !got.Geodata.LastUpdatedAt.Equal(updatedAt) {
		t.Fatalf("expected Geodata.LastUpdatedAt preserved as %v, got %v", updatedAt, got.Geodata.LastUpdatedAt)
	}
	if got.Geodata.AutoUpdateCron != "0 3 * * 0" {
		t.Fatalf("expected AutoUpdateCron updated, got %q", got.Geodata.AutoUpdateCron)
	}
}

func TestGlobalGroupUpsertDeleteResetGuards(t *testing.T) {
	cfgDir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.8.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	// Renaming GLOBAL must be rejected.
	if err := svc.UpsertGroup(context.Background(), "GLOBAL", "name: NotGlobal\ntype: select\nproxies:\n  - DIRECT\n"); err == nil {
		t.Fatal("expected renaming GLOBAL to be rejected")
	}

	// Saving customized GLOBAL must succeed.
	if err := svc.UpsertGroup(context.Background(), "GLOBAL", "name: GLOBAL\ntype: select\nproxies:\n  - DIRECT\n"); err != nil {
		t.Fatalf("UpsertGroup GLOBAL failed: %v", err)
	}
	ov, _ := svc.store.LoadOverrides()
	if _, ok := ov.GroupPatches["GLOBAL"]; !ok {
		t.Fatalf("expected GLOBAL in GroupPatches, got %+v", ov.GroupPatches)
	}

	// Deleting GLOBAL must be rejected.
	if err := svc.DeleteGroup(context.Background(), "GLOBAL"); err == nil {
		t.Fatal("expected DeleteGroup(GLOBAL) to be rejected")
	}

	// Resetting GLOBAL must clear GroupPatches["GLOBAL"].
	if err := svc.ResetGroupOverride(context.Background(), "GLOBAL"); err != nil {
		t.Fatalf("ResetGroupOverride GLOBAL failed: %v", err)
	}
	ov2, _ := svc.store.LoadOverrides()
	if _, ok := ov2.GroupPatches["GLOBAL"]; ok {
		t.Fatalf("expected GLOBAL cleared from GroupPatches after reset, got %+v", ov2.GroupPatches)
	}
}
