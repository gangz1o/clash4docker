package home

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"sort"
	"strings"
	"time"
)

const (
	tailscaleLocalAPIHost = "http://local-tailscaled.sock"
	tailscaleProbeTimeout = 2 * time.Second
)

var defaultTailscaleSocketPaths = []string{
	"/var/run/tailscale/tailscaled.sock",
	"/run/tailscale/tailscaled.sock",
	"/var/lib/tailscale/tailscaled.sock",
	"/tmp/tailscaled.sock",
}

type TailscaleStatus struct {
	Available        bool     `json:"available"`
	DetectionSource  string   `json:"detectionSource"` // "localapi" | "interface" | "none"
	SocketPath       string   `json:"socketPath,omitempty"`
	BackendState     string   `json:"backendState,omitempty"`
	Online           bool     `json:"online"`
	SelfHostname     string   `json:"selfHostname,omitempty"`
	DNSName          string   `json:"dnsName,omitempty"`
	TailscaleIPv4    string   `json:"tailscaleIpv4,omitempty"`
	TailscaleIPv6    string   `json:"tailscaleIpv6,omitempty"`
	TailscaleIPs     []string `json:"tailscaleIps,omitempty"`
	AuthURL          string   `json:"authUrl,omitempty"`
	TailnetName      string   `json:"tailnetName,omitempty"`
	MagicDNSSuffix   string   `json:"magicDnsSuffix,omitempty"`
	PeerCount        int      `json:"peerCount"`
	OnlinePeerCount  int      `json:"onlinePeerCount"`
	AdvertisedRoutes []string `json:"advertisedRoutes,omitempty"`
	IsExitNode       bool     `json:"isExitNode"`
	Error            string   `json:"error,omitempty"`
}

type tsLocalStatusResponse struct {
	BackendState   string   `json:"BackendState"`
	AuthURL        string   `json:"AuthURL"`
	TailscaleIPs   []string `json:"TailscaleIPs"`
	Self           *tsPeer  `json:"Self"`
	Peer           map[string]*tsPeer `json:"Peer"`
	CurrentTailnet *struct {
		Name            string `json:"Name"`
		MagicDNSSuffix  string `json:"MagicDNSSuffix"`
		MagicDNSEnabled bool   `json:"MagicDNSEnabled"`
	} `json:"CurrentTailnet"`
}

type tsPeer struct {
	HostName       string   `json:"HostName"`
	DNSName        string   `json:"DNSName"`
	TailscaleIPs   []string `json:"TailscaleIPs"`
	Online         bool     `json:"Online"`
	ExitNodeOption bool     `json:"ExitNodeOption"`
	PrimaryRoutes  []string `json:"PrimaryRoutes"`
}

type tsLocalPrefsResponse struct {
	AdvertiseRoutes []string `json:"AdvertiseRoutes"`
}

// ProbeTailscale queries Tailscale LocalAPI over unix socket when accessible,
// gracefully falling back to inspecting local network interfaces for Tailnet CGNAT IPs.
func ProbeTailscale(ctx context.Context, customSocketPath string) TailscaleStatus {
	candidates := candidateSocketPaths(customSocketPath)
	var lastErr string
	for _, sock := range candidates {
		info, err := os.Stat(sock)
		if err != nil || info.IsDir() {
			continue
		}
		st, err := probeTailscaleSocket(ctx, sock)
		if err == nil {
			return st
		}
		lastErr = err.Error()
	}

	// Fallback: inspect host interfaces for tailscale0 / 100.64.0.0/10 addresses.
	if fallback := probeTailscaleInterfaces(); fallback.Available {
		fallback.Error = lastErr
		return fallback
	}

	return TailscaleStatus{
		Available:       false,
		DetectionSource: "none",
		Error:           lastErr,
	}
}

func candidateSocketPaths(custom string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(defaultTailscaleSocketPaths)+2)
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	add(custom)
	add(os.Getenv("GLASH_TAILSCALE_SOCK"))
	for _, p := range defaultTailscaleSocketPaths {
		add(p)
	}
	return out
}

func probeTailscaleSocket(ctx context.Context, sockPath string) (TailscaleStatus, error) {
	dialer := &net.Dialer{Timeout: tailscaleProbeTimeout}
	client := &http.Client{
		Timeout: tailscaleProbeTimeout,
		Transport: &http.Transport{
			DialContext: func(dCtx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(dCtx, "unix", sockPath)
			},
			DisableKeepAlives: true,
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tailscaleLocalAPIHost+"/localapi/v0/status", nil)
	if err != nil {
		return TailscaleStatus{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return TailscaleStatus{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return TailscaleStatus{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return TailscaleStatus{}, &socketAPIError{status: resp.StatusCode, body: strings.TrimSpace(string(body))}
	}

	var raw tsLocalStatusResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return TailscaleStatus{}, err
	}

	st := TailscaleStatus{
		Available:       true,
		DetectionSource: "localapi",
		SocketPath:      sockPath,
		BackendState:    raw.BackendState,
		AuthURL:         strings.TrimSpace(raw.AuthURL),
		Online:          strings.EqualFold(raw.BackendState, "Running"),
	}

	ips := raw.TailscaleIPs
	if len(ips) == 0 && raw.Self != nil {
		ips = raw.Self.TailscaleIPs
	}
	for _, ipStr := range ips {
		addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
		if err != nil {
			continue
		}
		st.TailscaleIPs = append(st.TailscaleIPs, addr.String())
		if addr.Is4() && st.TailscaleIPv4 == "" {
			st.TailscaleIPv4 = addr.String()
		}
		if addr.Is6() && st.TailscaleIPv6 == "" {
			st.TailscaleIPv6 = addr.String()
		}
	}

	if raw.Self != nil {
		st.SelfHostname = raw.Self.HostName
		st.DNSName = strings.TrimSuffix(strings.TrimSpace(raw.Self.DNSName), ".")
		st.IsExitNode = raw.Self.ExitNodeOption
		if raw.Self.Online {
			st.Online = true
		}
		for _, r := range raw.Self.PrimaryRoutes {
			if r != "" {
				st.AdvertisedRoutes = append(st.AdvertisedRoutes, r)
			}
		}
	}

	if raw.CurrentTailnet != nil {
		st.TailnetName = raw.CurrentTailnet.Name
		st.MagicDNSSuffix = raw.CurrentTailnet.MagicDNSSuffix
	}

	for _, peer := range raw.Peer {
		if peer == nil {
			continue
		}
		st.PeerCount++
		if peer.Online {
			st.OnlinePeerCount++
		}
	}

	// Best-effort read of /localapi/v0/prefs for advertised routes & exit-node routes.
	if prefsReq, pErr := http.NewRequestWithContext(ctx, http.MethodGet, tailscaleLocalAPIHost+"/localapi/v0/prefs", nil); pErr == nil {
		if prefsResp, doErr := client.Do(prefsReq); doErr == nil {
			defer prefsResp.Body.Close()
			if prefsResp.StatusCode == http.StatusOK {
				var prefs tsLocalPrefsResponse
				if pb, rErr := io.ReadAll(io.LimitReader(prefsResp.Body, 512*1024)); rErr == nil && json.Unmarshal(pb, &prefs) == nil {
					seen := map[string]bool{}
					for _, r := range st.AdvertisedRoutes {
						seen[r] = true
					}
					for _, r := range prefs.AdvertiseRoutes {
						r = strings.TrimSpace(r)
						if r == "0.0.0.0/0" || r == "::/0" {
							st.IsExitNode = true
							continue
						}
						if r != "" && !seen[r] {
							seen[r] = true
							st.AdvertisedRoutes = append(st.AdvertisedRoutes, r)
						}
					}
				}
			}
		}
	}

	sort.Strings(st.AdvertisedRoutes)
	return st, nil
}

type socketAPIError struct {
	status int
	body   string
}

func (e *socketAPIError) Error() string {
	if e.body != "" {
		return "Tailscale LocalAPI HTTP " + http.StatusText(e.status) + ": " + e.body
	}
	return "Tailscale LocalAPI HTTP " + http.StatusText(e.status)
}

var (
	tailscaleCGNATPrefix = netip.MustParsePrefix("100.64.0.0/10")
	tailscaleIPv6Prefix  = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
)

func probeTailscaleInterfaces() TailscaleStatus {
	ifaces, err := net.Interfaces()
	if err != nil {
		return TailscaleStatus{DetectionSource: "none"}
	}
	var v4, v6 string
	var ips []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		nameLower := strings.ToLower(iface.Name)
		isTSName := strings.HasPrefix(nameLower, "tailscale") || strings.HasPrefix(nameLower, "ts")
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			addr, ok := netip.AddrFromSlice(ipNet.IP)
			if !ok {
				continue
			}
			addr = addr.Unmap()
			if tailscaleCGNATPrefix.Contains(addr) || tailscaleIPv6Prefix.Contains(addr) || isTSName {
				if addr.IsLinkLocalUnicast() {
					continue
				}
				ips = append(ips, addr.String())
				if addr.Is4() && v4 == "" {
					v4 = addr.String()
				}
				if addr.Is6() && v6 == "" {
					v6 = addr.String()
				}
			}
		}
	}
	if len(ips) == 0 {
		return TailscaleStatus{DetectionSource: "none"}
	}
	return TailscaleStatus{
		Available:       true,
		DetectionSource: "interface",
		BackendState:    "Running",
		Online:          true,
		TailscaleIPv4:   v4,
		TailscaleIPv6:   v6,
		TailscaleIPs:    ips,
	}
}

// DetectLocalLANSubnets returns private IPv4 subnets attached to active non-container host interfaces,
// useful for auto-suggesting Tailscale subnet routes and phone-side LAN routing rules.
func DetectLocalLANSubnets() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		lower := strings.ToLower(iface.Name)
		if strings.HasPrefix(lower, "docker") || strings.HasPrefix(lower, "veth") ||
			strings.HasPrefix(lower, "br-") || strings.HasPrefix(lower, "tailscale") ||
			strings.HasPrefix(lower, "utun") || strings.HasPrefix(lower, "tun") ||
			strings.HasPrefix(lower, "glash") || strings.HasPrefix(lower, "meta") ||
			strings.HasPrefix(lower, "lo") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			addr, ok := netip.AddrFromSlice(ipNet.IP)
			if !ok {
				continue
			}
			addr = addr.Unmap()
			if !addr.Is4() || !addr.IsPrivate() {
				continue
			}
			ones, bits := ipNet.Mask.Size()
			if bits != 32 || ones < 8 || ones > 30 {
				continue
			}
			prefix := netip.PrefixFrom(addr, ones).Masked().String()
			if !seen[prefix] {
				seen[prefix] = true
				out = append(out, prefix)
			}
		}
	}
	sort.Strings(out)
	return out
}
