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
)

const (
	capNetAdminBit = 12
	capNetRawBit   = 13
)

type GeodataStatus struct {
	GeoIPMetaDB bool `json:"geoipMetadb"`
	GeoSiteDat  bool `json:"geositeDat"`
	CountryMMDB bool `json:"countryMmdb"`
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
	IPv4Forward    bool             `json:"ipv4Forward"`
	IPv6Forward    bool             `json:"ipv6Forward"`
	HasNftables    bool             `json:"hasNftables"`
	HasIptables    bool             `json:"hasIptables"`
	Port53Occupied bool             `json:"port53Occupied"`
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
	tunDev := fileExists("/dev/net/tun")
	netAdmin := hasCapNetAdmin()
	netRaw := hasCapNetRaw()
	geodata := GeodataStatus{
		GeoIPMetaDB: fileExists(filepath.Join(configDir, "geoip.metadb")),
		GeoSiteDat:  fileExists(filepath.Join(configDir, "geosite.dat")),
		CountryMMDB: fileExists(filepath.Join(configDir, "country.mmdb")),
		SmartModel:  fileExists(filepath.Join(configDir, "Model.bin")),
	}
	netStatus := probeNetwork(tunDev, netAdmin)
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

func probeNetwork(tunDev, netAdmin bool) NetworkStatus {
	ips := listHostLANIPs()
	netMode := detectNetworkMode(ips)
	v4Fwd := readSysctlBool("/proc/sys/net/ipv4/ip_forward")
	v6Fwd := readSysctlBool("/proc/sys/net/ipv6/conf/all/forwarding")
	hasNft := hasBinary("nft") || fileExists("/proc/net/nf_tables") || fileExists("/sys/module/nf_tables")
	hasIpt := hasBinary("iptables") || fileExists("/proc/net/ip_tables_names")
	port53 := isPort53Occupied()

	hints := make([]DiagnosticHint, 0, 4)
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
	if runtime.GOOS == "linux" && tunDev && netAdmin && !hasNft {
		hints = append(hints, DiagnosticHint{
			Level:   "warn",
			Code:    "no_nftables",
			Title:   "未检测到 nftables 支持",
			Message: "若开启 TUN 后无法上网，请在 TUN 设置中关闭「自动重定向 (auto-redirect)」，回退到纯 TUN 路由模式。",
		})
	}
	if port53 {
		hints = append(hints, DiagnosticHint{
			Level:   "info",
			Code:    "port53_occupied",
			Title:   "53 端口已被宿主机占用",
			Message: "检测到 53 端口已有 DNS 服务运行（如 systemd-resolved 或 AdGuardHome），请保持 Mihomo DNS 监听在非 53 端口（如 1053）或配合 TUN dns-hijack 使用。",
		})
	}

	return NetworkStatus{
		NetworkMode:    netMode,
		IPv4Forward:    v4Fwd,
		IPv6Forward:    v6Fwd,
		HasNftables:    hasNft,
		HasIptables:    hasIpt,
		Port53Occupied: port53,
		HostIPs:        ips,
		Hints:          hints,
	}
}

func detectNetworkMode(lanIPs []string) string {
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
	ifaces, err := net.Interfaces()
	if err != nil {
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

func listHostLANIPs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []string{}
	}
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		// Skip virtual tunnel/docker bridge interfaces when listing primary LAN IPs if real IPs exist.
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

func isPort53Occupied() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	pidFile := os.Getenv("PID_FILE")
	if pidFile == "" {
		pidFile = "/var/run/mihomo.pid"
	}
	ownInodes := collectMihomoSocketInodes("/proc", pidFile)
	return isPort53OccupiedInProc("/proc", ownInodes)
}

func isPort53OccupiedInProc(procRoot string, ownInodes map[string]struct{}) bool {
	tables := []struct {
		name  string
		isTCP bool
	}{
		{name: "udp", isTCP: false},
		{name: "udp6", isTCP: false},
		{name: "tcp", isTCP: true},
		{name: "tcp6", isTCP: true},
	}
	for _, tbl := range tables {
		f, err := os.Open(filepath.Join(procRoot, "net", tbl.name))
		if err != nil {
			continue
		}
		occupied := scanProcNetForPort53(f, tbl.isTCP, ownInodes)
		_ = f.Close()
		if occupied {
			return true
		}
	}
	return false
}

func scanProcNetForPort53(r io.Reader, isTCP bool, ownInodes map[string]struct{}) bool {
	scanner := bufio.NewScanner(r)
	first := true
	for scanner.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(scanner.Text())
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
		// For TCP/TCP6, state "0A" is LISTEN; for UDP/UDP6, "07" is bound listening socket.
		state := strings.ToUpper(fields[3])
		if (isTCP && state != "0A") || (!isTCP && state != "07") {
			continue
		}
		// Exclude sockets owned by Mihomo itself (field[9] is the socket inode).
		if len(fields) >= 10 && len(ownInodes) > 0 {
			if _, isOwn := ownInodes[fields[9]]; isOwn {
				continue
			}
		}
		return true
	}
	return false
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
