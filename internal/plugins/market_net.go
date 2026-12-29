package plugins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ResolveRawFileURL converts a GitHub/Gitee repo URL or static HTTPS base URL + relative path
// into a downloadable raw file URL.
func ResolveRawFileURL(repoURL, branch, relPath string) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(repoURL), "/")
	rel := strings.TrimLeft(strings.TrimSpace(relPath), "/")
	if base == "" {
		return "", fmt.Errorf("仓库地址不能为空")
	}
	if strings.HasPrefix(rel, "http://") || strings.HasPrefix(rel, "https://") {
		return rel, nil
	}
	if strings.Contains(rel, "..") {
		return "", fmt.Errorf("非法的文件相对路径: %q", relPath)
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("仓库地址无效: %s", repoURL)
	}
	if strings.TrimSpace(branch) == "" {
		branch = "main"
	}

	host := strings.ToLower(u.Hostname())
	cleanPath := strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	parts := strings.Split(cleanPath, "/")

	switch host {
	case "github.com":
		if len(parts) < 2 {
			return "", fmt.Errorf("GitHub 仓库地址格式应为 https://github.com/<owner>/<repo>")
		}
		return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", parts[0], parts[1], branch, rel), nil
	case "gitee.com":
		if len(parts) < 2 {
			return "", fmt.Errorf("Gitee 仓库地址格式应为 https://gitee.com/<owner>/<repo>")
		}
		return fmt.Sprintf("https://gitee.com/%s/%s/raw/%s/%s", parts[0], parts[1], branch, rel), nil
	case "raw.githubusercontent.com":
		if len(parts) >= 3 {
			return base + "/" + rel, nil
		}
		return fmt.Sprintf("%s/%s/%s", base, branch, rel), nil
	default:
		return base + "/" + rel, nil
	}
}

// RepoSlug normalizes a repository URL into a stable identifier used for download stats.
func RepoSlug(repoURL string) string {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(repoURL), "/"))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(repoURL))
	}
	p := strings.Trim(strings.TrimSuffix(u.Path, ".git"), "/")
	host := strings.ToLower(u.Hostname())
	if host == "github.com" || host == "raw.githubusercontent.com" {
		parts := strings.Split(p, "/")
		if len(parts) >= 2 {
			return strings.ToLower(parts[0] + "/" + parts[1])
		}
	}
	if p == "" {
		return host
	}
	return strings.ToLower(host + "/" + p)
}

func resolveEntryIconRel(pluginID, iconPath, manifestIcon string) string {
	if s := strings.TrimSpace(iconPath); s != "" {
		return s
	}
	ic := strings.TrimSpace(manifestIcon)
	if ic == "" {
		return ""
	}
	if strings.HasPrefix(ic, "http://") || strings.HasPrefix(ic, "https://") || strings.Contains(ic, "/") {
		return ic
	}
	return "plugins/" + pluginID + "/" + ic
}

func detectImageContentType(raw []byte, pathHint string) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	lowerHint := strings.ToLower(pathHint)
	if strings.HasSuffix(lowerHint, ".svg") || bytes.Contains(trimmed[:min(256, len(trimmed))], []byte("<svg")) {
		return "image/svg+xml"
	}
	detected := http.DetectContentType(trimmed)
	switch detected {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/x-icon":
		return detected
	}
	return ""
}

func extFromContentType(ct, fallbackPath string) string {
	switch ct {
	case "image/svg+xml":
		return ".svg"
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	default:
		if ext := strings.ToLower(filepath.Ext(fallbackPath)); ext != "" && len(ext) <= 6 {
			return ext
		}
		return ".png"
	}
}

// validateMarketURL rejects local hostnames and literal private/loopback/link-local IPs
// while allowing public domains that resolve to proxy Fake-IPs (e.g. 198.18.0.0/15 or fd00::/8 ULA).
func validateMarketURL(u *url.URL) error {
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return fmt.Errorf("地址缺少主机名")
	}
	lowerHost := strings.ToLower(strings.TrimSuffix(host, "."))
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") ||
		strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".internal") {
		return fmt.Errorf("禁止访问本地或内网地址")
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if isNonPublicLiteralAddr(addr) {
			return fmt.Errorf("禁止访问私网、回环或保留地址")
		}
	}
	return nil
}

// validatePublicURL protects untrusted plugin HTTP calls (without http:lan) against SSRF
// while staying compatible with transparent proxy Fake-IP DNS resolution.
func validatePublicURL(ctx context.Context, u *url.URL) error {
	if err := validateMarketURL(u); err != nil {
		return err
	}
	host := strings.TrimSpace(u.Hostname())
	if _, err := netip.ParseAddr(host); err == nil {
		return nil
	}
	resolveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(resolveCtx, "ip", host)
	if err == nil {
		for _, ip := range ips {
			if isDisallowedResolvedIP(ip) {
				return fmt.Errorf("域名解析到内网或保留地址，已拒绝访问")
			}
		}
	}
	return nil
}

func isNonPublicLiteralAddr(addr netip.Addr) bool {
	a := addr.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() ||
		a.IsLinkLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	if a.Is4() {
		b := a.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return true
		}
		if b[0] == 198 && (b[1] == 18 || b[1] == 19) {
			return true
		}
	}
	return false
}

func isDisallowedResolvedIP(addr netip.Addr) bool {
	a := addr.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsLinkLocalUnicast() ||
		a.IsLinkLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	if a.Is4() {
		if a.IsPrivate() {
			return true
		}
		b := a.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return true
		}
	}
	return false
}

// CompareVersion compares two semver strings (e.g. "1.10.0" > "1.2.0").
func CompareVersion(a, b string) int {
	pa := parseVersionParts(a)
	pb := parseVersionParts(b)
	n := max(len(pa), len(pb))
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va > vb {
			return 1
		}
		if va < vb {
			return -1
		}
	}
	return strings.Compare(strings.TrimPrefix(strings.TrimSpace(a), "v"), strings.TrimPrefix(strings.TrimSpace(b), "v"))
}

func parseVersionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	segs := strings.Split(v, ".")
	out := make([]int, 0, len(segs))
	for _, s := range segs {
		n, _ := strconv.Atoi(s)
		out = append(out, n)
	}
	return out
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

func cloneInt64Map(src map[string]int64) map[string]int64 {
	out := make(map[string]int64, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
