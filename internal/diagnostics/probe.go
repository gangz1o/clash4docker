package diagnostics

import (
	"bufio"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

const (
	capNetAdminBit = 12
	capNetRawBit   = 13
)

var (
	staticBinOnce sync.Once
	cachedNftBin  bool
	cachedIptBin  bool
)

func checkFirewallBinaries() (hasNftBin, hasIptBin bool) {
	staticBinOnce.Do(func() {
		cachedNftBin = hasBinary("nft")
		cachedIptBin = hasBinary("iptables")
	})
	return cachedNftBin, cachedIptBin
}

type GeodataStatus struct {
	GeoIPMetaDB bool `json:"geoipMetadb"`
	GeoSiteDat  bool `json:"geositeDat"`
	CountryMMDB bool `json:"countryMmdb"`
	ASNMMDB     bool `json:"asnMmdb"`
	SmartModel  bool `json:"smartModel"`
}

type DiagnosticHint struct {
	Level   string `json:"level"` // info | warn | error
	Code    string `json:"code"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

type NetworkStatus struct {
	NetworkMode    string           `json:"networkMode"` // host | bridge | none | unknown
	InContainer    bool             `json:"inContainer,omitempty"`
	HostPID        bool             `json:"hostPid,omitempty"`
	IPv4Forward    bool             `json:"ipv4Forward"`
	IPv6Forward    bool             `json:"ipv6Forward"`
	HasNftables    bool             `json:"hasNftables"`
	HasIptables    bool             `json:"hasIptables"`
	Port53Occupied bool             `json:"port53Occupied"`
	IsOpenWrt      bool             `json:"isOpenWrt,omitempty"`
	OpenWrtVersion string           `json:"openWrtVersion,omitempty"`
	FlowOffloading bool             `json:"flowOffloading,omitempty"`
	HostIPs        []string         `json:"hostIps"`
	Hints          []DiagnosticHint `json:"hints"`
}

type Report struct {
	ConfigDirWritable bool          `json:"configDirWritable"`
	TunDevicePresent  bool          `json:"tunDevicePresent"`
	HasNetAdmin       bool          `json:"hasNetAdmin"`
	HasNetRaw         bool          `json:"hasNetRaw"`
	TunReady          bool          `json:"tunReady"`
	Geodata           GeodataStatus `json:"geodata"`
	HooksCount        int           `json:"hooksCount"`
	Network           NetworkStatus `json:"network"`
}

func Probe(configDir, hooksDir string, readOnly bool) Report {
	return ProbeWithMihomoPID(configDir, hooksDir, readOnly, 0)
}

// ProbeWithMihomoPID probes runtime environment diagnostics while using known mihomoPID
// to avoid expensive /proc directory scans when checking port 53 listeners.
func ProbeWithMihomoPID(configDir, hooksDir string, readOnly bool, mihomoPID int) Report {
	tunDev := fileExists("/dev/net/tun")
	netAdmin := hasCapNetAdmin()
	netRaw := hasCapNetRaw()
	geodata := GeodataStatus{
		GeoIPMetaDB: hasFileCaseInsensitive(configDir, "geoip.metadb"),
		GeoSiteDat:  hasFileCaseInsensitive(configDir, "geosite.dat"),
		CountryMMDB: hasFileCaseInsensitive(configDir, "country.mmdb"),
		ASNMMDB:     hasFileCaseInsensitive(configDir, "ASN.mmdb"),
		SmartModel:  hasFileCaseInsensitive(configDir, "Model.bin"),
	}
	netStatus := probeNetwork(tunDev, netAdmin, mihomoPID)
	return Report{
		ConfigDirWritable: !readOnly,
		TunDevicePresent:  tunDev,
		HasNetAdmin:       netAdmin,
		HasNetRaw:         netRaw,
		TunReady:          tunDev && netAdmin,
		Geodata:           geodata,
		HooksCount:        countExecutableHooks(hooksDir),
		Network:           netStatus,
	}
}

func probeNetwork(tunDev, netAdmin bool, mihomoPID int) NetworkStatus {
	ifaces, _ := net.Interfaces()
	ips := listHostLANIPsFrom(ifaces)
	inContainer := runtime.GOOS == "linux" && (fileExists("/.dockerenv") || fileExists("/run/.containerenv"))
	hostPID := detectHostPID(inContainer)
	netMode := detectNetworkModeFrom(ips, ifaces)
	v4Fwd := readSysctlBool("/proc/sys/net/ipv4/ip_forward")
	v6Fwd := readSysctlBool("/proc/sys/net/ipv6/conf/all/forwarding")
	nftBin, iptBin := checkFirewallBinaries()
	hasNft := nftBin || fileExists("/proc/net/nf_tables") || fileExists("/sys/module/nf_tables")
	hasIpt := iptBin || fileExists("/proc/net/ip_tables_names")
	port53 := isPort53Occupied(mihomoPID)
	isOpenWrt, openWrtVer, flowOffloading := detectOpenWrtFrom("/etc/openwrt_release", "/etc/config/firewall")

	hints := make([]DiagnosticHint, 0, 5)
	if netMode == "bridge" {
		hints = append(hints, DiagnosticHint{
			Level:   "info",
			Code:    "bridge_mode",
			Title:   "当前处于 Bridge 容器网络",
			Message: "标准代理端口可正常使用；若需作为 NAS/局域网透明旁路由（TUN），建议切换 docker-compose 为 network_mode: host。",
		})
	}
	if runtime.GOOS == "linux" && !v4Fwd && netMode == "host" {
		hints = append(hints, DiagnosticHint{
			Level:   "warn",
			Code:    "ipv4_forward_disabled",
			Title:   "宿主机未开启 IPv4 转发",
			Message: "旁路由转发其他局域网设备流量需要开启内核转发：sysctl -w net.ipv4.ip_forward=1。",
		})
	}
	if isOpenWrt && flowOffloading {
		hints = append(hints, DiagnosticHint{
			Level:   "warn",
			Code:    "openwrt_flow_offloading",
			Title:   "OpenWrt 已开启防火墙 Flow Offloading",
			Message: "检测到 /etc/config/firewall 启用了软件/硬件流量分载，可能导致部分局域网流量绕过 TUN/TProxy 分流；若出现分流异常，请在 LuCI「网络 → 防火墙 → 路由/NAT 分载」中关闭。",
		})
	}
	if runtime.GOOS == "linux" && tunDev && netAdmin && !hasNft {
		hints = append(hints, DiagnosticHint{
			Level:   "warn",
			Code:    "no_nftables",
			Title:   "未检测到 nftables 支持",
			Message: "若开启 TUN 后无法上网，请在 TUN 设置中关闭「自动重定向 (auto-redirect)」，回退到纯 TUN 路由模式。",
		})
	}
	if port53 {
		msg := "检测到 53 端口已有 DNS 服务运行（如 systemd-resolved 或 AdGuardHome），请保持 Mihomo DNS 监听在非 53 端口（如 1053）或配合 TUN dns-hijack 使用。"
		if isOpenWrt {
			msg = "检测到 OpenWrt dnsmasq 正在使用 53 端口，请保持 Mihomo DNS 监听在 :1053，并在 LuCI「服务 → Glash」中开启 dnsmasq 上游转发或 TUN DNS 劫持。"
		}
		hints = append(hints, DiagnosticHint{
			Level:   "info",
			Code:    "port53_occupied",
			Title:   "53 端口已被宿主机占用",
			Message: msg,
		})
	}

	return NetworkStatus{
		NetworkMode:    netMode,
		InContainer:    inContainer,
		HostPID:        hostPID,
		IPv4Forward:    v4Fwd,
		IPv6Forward:    v6Fwd,
		HasNftables:    hasNft,
		HasIptables:    hasIpt,
		Port53Occupied: port53,
		IsOpenWrt:      isOpenWrt,
		OpenWrtVersion: openWrtVer,
		FlowOffloading: flowOffloading,
		HostIPs:        ips,
		Hints:          hints,
	}
}

func detectOpenWrtFrom(releasePath, firewallCfgPath string) (bool, string, bool) {
	raw, err := os.ReadFile(releasePath)
	if err != nil {
		return false, "", false
	}
	var desc, rel string
	scanner := bufio.NewScanner(strings.NewReader(string(raw)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch strings.TrimSpace(k) {
		case "DISTRIB_DESCRIPTION":
			desc = v
		case "DISTRIB_RELEASE":
			rel = v
		}
	}
	ver := desc
	if ver == "" {
		ver = rel
	}
	return true, ver, detectOpenWrtFlowOffloading(firewallCfgPath)
}

func detectOpenWrtFlowOffloading(firewallCfgPath string) bool {
	if firewallCfgPath == "" {
		return false
	}
	f, err := os.Open(firewallCfgPath)
	if err != nil {
		return false
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[0] == "option" &&
			(fields[1] == "flow_offloading" || fields[1] == "flow_offloading_hw") {
			val := strings.Trim(fields[2], `"'`)
			if val == "1" || strings.EqualFold(val, "true") || strings.EqualFold(val, "yes") {
				return true
			}
		}
	}
	return false
}

func detectNetworkModeFrom(lanIPs []string, ifaces []net.Interface) string {
	if runtime.GOOS != "linux" {
		return "host"
	}
	inContainer := fileExists("/.dockerenv") || fileExists("/run/.containerenv")
	if !inContainer {
		return "host"
	}
	if len(lanIPs) == 0 {
		return "none"
	}
	if len(ifaces) == 0 {
		return "unknown"
	}
	nonLoopback := 0
	hasHostLikeIface := false
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		nonLoopback++
		name := iface.Name
		if strings.HasPrefix(name, "enp") || strings.HasPrefix(name, "eno") ||
			strings.HasPrefix(name, "ens") || strings.HasPrefix(name, "wlan") ||
			strings.HasPrefix(name, "wlp") || strings.HasPrefix(name, "br-") ||
			strings.HasPrefix(name, "docker0") || strings.HasPrefix(name, "bond") ||
			strings.HasPrefix(name, "ovs_eth") {
			hasHostLikeIface = true
		}
	}
	if hasHostLikeIface || nonLoopback >= 3 {
		return "host"
	}
	// Typical single eth0 with 172.17-31.x.x indicates Docker bridge mode.
	for _, ip := range lanIPs {
		if strings.HasPrefix(ip, "172.") {
			return "bridge"
		}
	}
	return "bridge"
}

func listHostLANIPsFrom(ifaces []net.Interface) []string {
	if len(ifaces) == 0 {
		return []string{}
	}
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() {
				continue
			}
			ipStr := v4.String()
			if !seen[ipStr] {
				seen[ipStr] = true
				out = append(out, ipStr)
			}
		}
	}
	return out
}

func isPort53Occupied(mihomoPID int) bool {
	if runtime.GOOS != "linux" && runtime.GOOS != "android" {
		return false
	}
	// Fast path: check /proc/net/{udp,udp6,tcp,tcp6} FIRST.
	// If nothing listens on port 53 at all, skip expensive /proc/<pid>/fd scanning completely!
	listenerInodes := collectPort53ListenerInodes("/proc")
	if len(listenerInodes) == 0 {
		return false
	}
	pidFile := os.Getenv("PID_FILE")
	if pidFile == "" {
		pidFile = "/var/run/mihomo.pid"
	}
	ownInodes := collectMihomoSocketInodesFast("/proc", pidFile, mihomoPID)
	for _, inode := range listenerInodes {
		if inode == "" {
			return true
		}
		if _, isOwn := ownInodes[inode]; !isOwn {
			return true
		}
	}
	return false
}

func collectPort53ListenerInodes(procRoot string) []string {
	tables := []struct {
		name  string
		isTCP bool
	}{
		{name: "udp", isTCP: false},
		{name: "udp6", isTCP: false},
		{name: "tcp", isTCP: true},
		{name: "tcp6", isTCP: true},
	}
	var inodes []string
	for _, tbl := range tables {
		f, err := os.Open(filepath.Join(procRoot, "net", tbl.name))
		if err != nil {
			continue
		}
		inodes = appendPort53ListenerInodes(f, tbl.isTCP, inodes)
		_ = f.Close()
	}
	return inodes
}

func appendPort53ListenerInodes(r io.Reader, isTCP bool, dst []string) []string {
	scanner := bufio.NewScanner(r)
	first := true
	for scanner.Scan() {
		if first {
			first = false
			continue
		}
		line := scanner.Text()
		// Fast prefilter before strings.Fields allocation: port 53 in hex is ":0035".
		if !strings.Contains(line, ":0035") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		localAddr := fields[1]
		_, portHex, ok := strings.Cut(localAddr, ":")
		if !ok {
			continue
		}
		port, err := strconv.ParseUint(portHex, 16, 16)
		if err != nil || port != 53 {
			continue
		}
		state := strings.ToUpper(fields[3])
		if (isTCP && state != "0A") || (!isTCP && state != "07") {
			continue
		}
		inode := ""
		if len(fields) >= 10 {
			inode = fields[9]
		}
		dst = append(dst, inode)
	}
	return dst
}

func isPort53OccupiedInProc(procRoot string, ownInodes map[string]struct{}) bool {
	inodes := collectPort53ListenerInodes(procRoot)
	for _, inode := range inodes {
		if len(ownInodes) > 0 && inode != "" {
			if _, isOwn := ownInodes[inode]; isOwn {
				continue
			}
		}
		return true
	}
	return false
}

func collectMihomoSocketInodesFast(procRoot, pidFile string, knownPID int) map[string]struct{} {
	pids := map[string]struct{}{}
	if knownPID > 0 {
		pids[strconv.Itoa(knownPID)] = struct{}{}
	} else if pidFile != "" {
		if raw, err := os.ReadFile(pidFile); err == nil {
			if pid := strings.TrimSpace(string(raw)); isDigits(pid) {
				pids[pid] = struct{}{}
			}
		}
	}
	if len(pids) == 0 {
		return collectMihomoSocketInodes(procRoot, pidFile)
	}
	return readSocketInodesForPIDs(procRoot, pids)
}

func collectMihomoSocketInodes(procRoot, pidFile string) map[string]struct{} {
	pids := map[string]struct{}{}
	if pidFile != "" {
		if raw, err := os.ReadFile(pidFile); err == nil {
			if pid := strings.TrimSpace(string(raw)); isDigits(pid) {
				pids[pid] = struct{}{}
			}
		}
	}

	if entries, err := os.ReadDir(procRoot); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || !isDigits(entry.Name()) {
				continue
			}
			pid := entry.Name()
			if commRaw, err := os.ReadFile(filepath.Join(procRoot, pid, "comm")); err == nil {
				if strings.TrimSpace(string(commRaw)) == "mihomo" {
					pids[pid] = struct{}{}
					continue
				}
			}
			if cmdRaw, err := os.ReadFile(filepath.Join(procRoot, pid, "cmdline")); err == nil && len(cmdRaw) > 0 {
				argv0 := strings.SplitN(string(cmdRaw), "\x00", 2)[0]
				if filepath.Base(argv0) == "mihomo" {
					pids[pid] = struct{}{}
				}
			}
		}
	}

	return readSocketInodesForPIDs(procRoot, pids)
}

func readSocketInodesForPIDs(procRoot string, pids map[string]struct{}) map[string]struct{} {
	inodes := map[string]struct{}{}
	for pid := range pids {
		fdDir := filepath.Join(procRoot, pid, "fd")
		entries, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			target, err := os.Readlink(filepath.Join(fdDir, entry.Name()))
			if err != nil {
				continue
			}
			if strings.HasPrefix(target, "socket:[") && strings.HasSuffix(target, "]") {
				inode := target[len("socket:[") : len(target)-1]
				if inode != "" {
					inodes[inode] = struct{}{}
				}
			}
		}
	}
	return inodes
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func readSysctlBool(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(raw)) == "1"
}

func hasBinary(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func hasFileCaseInsensitive(dir, name string) bool {
	if strings.TrimSpace(dir) == "" || strings.TrimSpace(name) == "" {
		return false
	}
	if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() && info.Size() > 0 {
		return true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(entry.Name(), name) {
			continue
		}
		if info, err := os.Stat(filepath.Join(dir, entry.Name())); err == nil && !info.IsDir() && info.Size() > 0 {
			return true
		}
	}
	return false
}

func detectHostPID(inContainer bool) bool {
	if !inContainer {
		return true
	}
	raw, err := os.ReadFile("/proc/1/comm")
	if err != nil {
		return false
	}
	comm := strings.TrimSpace(string(raw))
	if comm == "" {
		return false
	}
	switch comm {
	case "tini", "glashd", "mihomo", "sh", "bash", "ash", "docker-init", "dumb-init":
		return false
	default:
		return true
	}
}

func hasCapNetAdmin() bool {
	return hasProcessCapability("/proc/self/status", capNetAdminBit)
}

func hasCapNetRaw() bool {
	return hasProcessCapability("/proc/self/status", capNetRawBit)
}

func hasProcessCapability(statusPath string, bit uint) bool {
	f, err := os.Open(statusPath)
	if err != nil {
		return false
	}
	defer f.Close()
	return parseCapEff(f, bit)
}

func parseCapEff(r io.Reader, bit uint) bool {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "CapEff:") {
			continue
		}
		hexStr := strings.TrimSpace(strings.TrimPrefix(line, "CapEff:"))
		mask, err := strconv.ParseUint(hexStr, 16, 64)
		if err != nil {
			return false
		}
		return (mask & (1 << bit)) != 0
	}
	return false
}

func countExecutableHooks(dir string) int {
	if dir == "" {
		return 0
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.Mode()&0o111 != 0 {
			count++
		}
	}
	return count
}
