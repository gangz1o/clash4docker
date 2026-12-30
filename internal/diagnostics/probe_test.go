package diagnostics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanProcNetForPort53DualStackAndSelfExclusion(t *testing.T) {
	procRoot := t.TempDir()
	netDir := filepath.Join(procRoot, "net")
	if err := os.MkdirAll(netDir, 0o755); err != nil {
		t.Fatalf("mkdir proc/net: %v", err)
	}

	// 1. Empty tables -> not occupied.
	writeProcTable := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(netDir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	header := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
	writeProcTable("udp", header)
	writeProcTable("udp6", header)
	writeProcTable("tcp", header)
	writeProcTable("tcp6", header)

	if isPort53OccupiedInProc(procRoot, nil) {
		t.Fatal("expected empty /proc/net tables to report port 53 unoccupied")
	}

	// 2. IPv6 UDP listener on port 53 (0x0035) with state 07 -> detected!
	writeProcTable("udp6", header+
		"   0: 00000000000000000000000000000000:0035 00000000000000000000000000000000:0000 07 00000000:00000000 00:00000000 00000000 0 0 99001 2\n")
	if !isPort53OccupiedInProc(procRoot, nil) {
		t.Fatal("expected udp6 port 53 listener to be detected")
	}

	// 3. Excluding Mihomo's own socket inode (99001) -> no false positive!
	own := map[string]struct{}{"99001": {}}
	if isPort53OccupiedInProc(procRoot, own) {
		t.Fatal("expected Mihomo's own udp6 :53 socket to be excluded")
	}

	// 4. Non-listening TCP6 connection (state 01 = ESTABLISHED) on port 53 must NOT trigger occupied.
	writeProcTable("tcp6", header+
		"   0: 00000000000000000000000000000000:0035 00000000000000000000000000000001:C350 01 00000000:00000000 00:00000000 00000000 0 0 88888 1\n")
	if isPort53OccupiedInProc(procRoot, own) {
		t.Fatal("expected ESTABLISHED tcp6 socket not to be treated as LISTEN")
	}

	// 5. Another process listening on tcp6 :53 (state 0A, inode 77777) -> detected even when Mihomo owns 99001.
	writeProcTable("tcp6", header+
		"   0: 00000000000000000000000000000000:0035 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000 0 0 77777 1\n")
	if !isPort53OccupiedInProc(procRoot, own) {
		t.Fatal("expected external tcp6 :53 LISTEN socket to be detected")
	}
}

func TestCollectMihomoSocketInodesFromMockProc(t *testing.T) {
	procRoot := t.TempDir()
	pid := "4321"
	fdDir := filepath.Join(procRoot, pid, "fd")
	if err := os.MkdirAll(fdDir, 0o755); err != nil {
		t.Fatalf("mkdir fdDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(procRoot, pid, "comm"), []byte("mihomo\n"), 0o644); err != nil {
		t.Fatalf("write comm: %v", err)
	}
	if err := os.Symlink("socket:[123456]", filepath.Join(fdDir, "7")); err != nil {
		t.Fatalf("symlink socket: %v", err)
	}
	if err := os.Symlink("/dev/null", filepath.Join(fdDir, "8")); err != nil {
		t.Fatalf("symlink devnull: %v", err)
	}

	inodes := collectMihomoSocketInodes(procRoot, "")
	if _, ok := inodes["123456"]; !ok {
		t.Fatalf("expected inode 123456 to be collected, got %+v", inodes)
	}
	if len(inodes) != 1 {
		t.Fatalf("expected only socket inodes, got %+v", inodes)
	}
}

func TestParseCapEff(t *testing.T) {
	// Bit 12 (CAP_NET_ADMIN) = 0x1000, Bit 13 (CAP_NET_RAW) = 0x2000 -> both = 0x3000.
	statusBoth := "Name:\tglashd\nCapEff:\t0000000000003000\n"
	if !parseCapEff(strings.NewReader(statusBoth), capNetAdminBit) {
		t.Fatal("expected CAP_NET_ADMIN true")
	}
	if !parseCapEff(strings.NewReader(statusBoth), capNetRawBit) {
		t.Fatal("expected CAP_NET_RAW true")
	}

	statusAdminOnly := "CapEff:\t0000000000001000\n"
	if !parseCapEff(strings.NewReader(statusAdminOnly), capNetAdminBit) {
		t.Fatal("expected CAP_NET_ADMIN true")
	}
	if parseCapEff(strings.NewReader(statusAdminOnly), capNetRawBit) {
		t.Fatal("expected CAP_NET_RAW false")
	}
}

func TestProbeGeodataAndHooks(t *testing.T) {
	cfgDir := t.TempDir()
	hooksDir := t.TempDir()

	for _, f := range []string{"geoip.metadb", "geosite.dat", "asn.mmdb", "Model.bin"} {
		if err := os.WriteFile(filepath.Join(cfgDir, f), []byte("data"), 0o644); err != nil {
			t.Fatalf("write %s: %v", f, err)
		}
	}
	if err := os.WriteFile(filepath.Join(hooksDir, "10-custom.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write hook: %v", err)
	}
	if err := os.WriteFile(filepath.Join(hooksDir, "README.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatalf("write non-exec: %v", err)
	}

	rep := Probe(cfgDir, hooksDir, false)
	if !rep.ConfigDirWritable {
		t.Fatal("expected ConfigDirWritable=true")
	}
	if !rep.Geodata.GeoIPMetaDB || !rep.Geodata.GeoSiteDat || rep.Geodata.CountryMMDB || !rep.Geodata.ASNMMDB || !rep.Geodata.SmartModel {
		t.Fatalf("unexpected geodata status: %+v", rep.Geodata)
	}
	if rep.HooksCount != 1 {
		t.Fatalf("expected HooksCount=1, got %d", rep.HooksCount)
	}
}

func TestDetectOpenWrtAndFlowOffloading(t *testing.T) {
	dir := t.TempDir()
	relFile := filepath.Join(dir, "openwrt_release")
	fwFile := filepath.Join(dir, "firewall")

	if err := os.WriteFile(relFile, []byte("DISTRIB_ID='OpenWrt'\nDISTRIB_RELEASE='24.10.0'\nDISTRIB_DESCRIPTION='OpenWrt 24.10.0 r28427'\n"), 0o644); err != nil {
		t.Fatalf("write release: %v", err)
	}
	if err := os.WriteFile(fwFile, []byte("config defaults\n\toption flow_offloading '1'\n\toption flow_offloading_hw '0'\n"), 0o644); err != nil {
		t.Fatalf("write firewall: %v", err)
	}

	isOW, ver, offload := detectOpenWrtFrom(relFile, fwFile)
	if !isOW || ver != "OpenWrt 24.10.0 r28427" || !offload {
		t.Fatalf("unexpected OpenWrt detection: isOW=%v ver=%q offload=%v", isOW, ver, offload)
	}

	if err := os.WriteFile(fwFile, []byte("config defaults\n\toption flow_offloading '0'\n"), 0o644); err != nil {
		t.Fatalf("write firewall off: %v", err)
	}
	isOW, _, offload = detectOpenWrtFrom(relFile, fwFile)
	if !isOW || offload {
		t.Fatalf("expected offload=false when disabled, got isOW=%v offload=%v", isOW, offload)
	}

	isOW, _, _ = detectOpenWrtFrom(filepath.Join(dir, "nonexistent"), fwFile)
	if isOW {
		t.Fatal("expected isOW=false when openwrt_release missing")
	}
}
