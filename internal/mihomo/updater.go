package mihomo

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxCoreArchiveBytes = 128 * 1024 * 1024
	maxCoreBinaryBytes  = 200 * 1024 * 1024
	maxReleaseNotesLen  = 2000
	updaterUserAgent    = "glash-core-updater/3.0"
)

var (
	githubAPILatestURL    = "https://api.github.com/repos/MetaCubeX/mihomo/releases/latest"
	githubWebLatestURL    = "https://github.com/MetaCubeX/mihomo/releases/latest"
	githubDownloadBaseURL = "https://github.com/MetaCubeX/mihomo/releases/download"

	semverRe = regexp.MustCompile(`v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?`)
	alphaRe  = regexp.MustCompile(`alpha-[0-9a-fA-F]+`)
)

// ReleaseInfo describes the latest official MetaCubeX/mihomo release.
type ReleaseInfo struct {
	TagName     string    `json:"tagName"`
	HTMLURL     string    `json:"htmlUrl"`
	Body        string    `json:"body,omitempty"`
	PublishedAt time.Time `json:"publishedAt,omitempty"`
	AssetName   string    `json:"assetName,omitempty"`
	DownloadURL string    `json:"downloadUrl,omitempty"`
	AssetSize   int64     `json:"assetSize,omitempty"`
	SHA256      string    `json:"sha256,omitempty"`
	CheckSource string    `json:"checkSource"` // "github-api" | "github-redirect"
}

type githubReleasePayload struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
		Digest             string `json:"digest"`
	} `json:"assets"`
}

// ProbeBinaryVersion runs `<binaryPath> -v` and extracts a normalized version string.
func ProbeBinaryVersion(ctx context.Context, binaryPath string) string {
	if strings.TrimSpace(binaryPath) == "" {
		return ""
	}
	info, err := os.Stat(binaryPath)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return ""
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	out, err := exec.CommandContext(runCtx, binaryPath, "-v").CombinedOutput()
	if err != nil {
		return ""
	}
	return NormalizeVersion(string(out))
}

// NormalizeVersion extracts a canonical version token such as "v1.19.33" or "alpha-abc123".
func NormalizeVersion(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if m := semverRe.FindStringSubmatch(trimmed); len(m) >= 4 {
		v := fmt.Sprintf("v%s.%s.%s", m[1], m[2], m[3])
		if len(m) >= 5 && m[4] != "" {
			v += "-" + m[4]
		}
		return v
	}
	if m := alphaRe.FindString(trimmed); m != "" {
		return m
	}
	return trimmed
}

type parsedSemver struct {
	major int
	minor int
	patch int
	pre   string
}

func parseSemver(raw string) (parsedSemver, bool) {
	m := semverRe.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) < 4 {
		return parsedSemver{}, false
	}
	maj, err1 := strconv.Atoi(m[1])
	min, err2 := strconv.Atoi(m[2])
	pat, err3 := strconv.Atoi(m[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return parsedSemver{}, false
	}
	pre := ""
	if len(m) >= 5 {
		pre = m[4]
	}
	return parsedSemver{major: maj, minor: min, patch: pat, pre: pre}, true
}

// CompareVersions compares two semver strings.
// Returns (-1, true) if a < b, (0, true) if a == b, (1, true) if a > b.
// Returns (0, false) if either input cannot be parsed as semver.
func CompareVersions(a, b string) (int, bool) {
	va, okA := parseSemver(a)
	vb, okB := parseSemver(b)
	if !okA || !okB {
		return 0, false
	}
	if va.major != vb.major {
		if va.major < vb.major {
			return -1, true
		}
		return 1, true
	}
	if va.minor != vb.minor {
		if va.minor < vb.minor {
			return -1, true
		}
		return 1, true
	}
	if va.patch != vb.patch {
		if va.patch < vb.patch {
			return -1, true
		}
		return 1, true
	}
	if va.pre == vb.pre {
		return 0, true
	}
	// Stable release is newer than a prerelease of the same major.minor.patch.
	if va.pre == "" {
		return 1, true
	}
	if vb.pre == "" {
		return -1, true
	}
	if va.pre < vb.pre {
		return -1, true
	}
	return 1, true
}

// AssetCandidates returns preferred release archive names in priority order for (goos, goarch).
func AssetCandidates(goos, goarch, tag string) []string {
	if tag == "" {
		return nil
	}
	switch goos {
	case "linux":
		switch goarch {
		case "amd64":
			return []string{
				fmt.Sprintf("mihomo-linux-amd64-compatible-%s.gz", tag),
				fmt.Sprintf("mihomo-linux-amd64-v1-%s.gz", tag),
				fmt.Sprintf("mihomo-linux-amd64-%s.gz", tag),
			}
		case "arm64":
			return []string{fmt.Sprintf("mihomo-linux-arm64-%s.gz", tag)}
		case "arm":
			return []string{fmt.Sprintf("mihomo-linux-armv7-%s.gz", tag)}
		case "386":
			return []string{fmt.Sprintf("mihomo-linux-386-%s.gz", tag)}
		}
	case "darwin":
		switch goarch {
		case "arm64":
			return []string{fmt.Sprintf("mihomo-darwin-arm64-%s.gz", tag)}
		case "amd64":
			return []string{
				fmt.Sprintf("mihomo-darwin-amd64-compatible-%s.gz", tag),
				fmt.Sprintf("mihomo-darwin-amd64-v1-%s.gz", tag),
				fmt.Sprintf("mihomo-darwin-amd64-%s.gz", tag),
			}
		}
	}
	return nil
}

// CheckLatestRelease fetches the latest MetaCubeX/mihomo release via GitHub API,
// automatically falling back to the rate-limit-free releases/latest redirect when needed.
func CheckLatestRelease(ctx context.Context, client *http.Client, goos, goarch string) (ReleaseInfo, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	info, apiErr := checkReleaseViaAPI(ctx, client, goos, goarch)
	if apiErr == nil {
		return info, nil
	}

	// Fallback to github.com/MetaCubeX/mihomo/releases/latest 302 redirect (no API rate limit).
	fallbackInfo, fbErr := checkReleaseViaRedirect(ctx, client, goos, goarch)
	if fbErr == nil {
		return fallbackInfo, nil
	}

	return ReleaseInfo{}, fmt.Errorf("检测最新版本失败: %w（备用检测也失败: %v）", apiErr, fbErr)
}

func checkReleaseViaAPI(ctx context.Context, client *http.Client, goos, goarch string) (ReleaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPILatestURL, nil)
	if err != nil {
		return ReleaseInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", updaterUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return ReleaseInfo{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ReleaseInfo{}, fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}

	var payload githubReleasePayload
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(&payload); err != nil {
		return ReleaseInfo{}, fmt.Errorf("解析 Release 数据失败: %w", err)
	}
	tag := strings.TrimSpace(payload.TagName)
	if tag == "" {
		return ReleaseInfo{}, errors.New("GitHub Release 缺少 tag_name")
	}

	info := ReleaseInfo{
		TagName:     tag,
		HTMLURL:     strings.TrimSpace(payload.HTMLURL),
		Body:        truncateRunes(strings.TrimSpace(payload.Body), maxReleaseNotesLen),
		PublishedAt: payload.PublishedAt,
		CheckSource: "github-api",
	}

	candidates := AssetCandidates(goos, goarch, tag)
	for _, want := range candidates {
		for _, asset := range payload.Assets {
			if asset.Name == want && asset.BrowserDownloadURL != "" {
				info.AssetName = asset.Name
				info.DownloadURL = asset.BrowserDownloadURL
				info.AssetSize = asset.Size
				if strings.HasPrefix(strings.ToLower(asset.Digest), "sha256:") {
					info.SHA256 = strings.ToLower(strings.TrimSpace(asset.Digest[len("sha256:"):]))
				}
				return info, nil
			}
		}
	}

	// Fallback to constructing the primary asset URL if release metadata omitted it.
	if len(candidates) > 0 {
		info.AssetName = candidates[0]
		info.DownloadURL = fmt.Sprintf("%s/%s/%s", strings.TrimRight(githubDownloadBaseURL, "/"), tag, candidates[0])
	}
	return info, nil
}

func checkReleaseViaRedirect(ctx context.Context, client *http.Client, goos, goarch string) (ReleaseInfo, error) {
	noRedirectClient := *client
	noRedirectClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubWebLatestURL, nil)
	if err != nil {
		return ReleaseInfo{}, err
	}
	req.Header.Set("User-Agent", updaterUserAgent)

	resp, err := noRedirectClient.Do(req)
	if err != nil {
		return ReleaseInfo{}, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return ReleaseInfo{}, fmt.Errorf("redirect probe HTTP %d", resp.StatusCode)
	}
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		return ReleaseInfo{}, errors.New("redirect 缺少 Location 头")
	}
	tag := strings.TrimSpace(path.Base(strings.Split(loc, "?")[0]))
	if tag == "" || tag == "latest" || tag == "releases" {
		return ReleaseInfo{}, fmt.Errorf("无法从 %q 提取版本号", loc)
	}

	info := ReleaseInfo{
		TagName:     tag,
		HTMLURL:     loc,
		CheckSource: "github-redirect",
	}
	if candidates := AssetCandidates(goos, goarch, tag); len(candidates) > 0 {
		info.AssetName = candidates[0]
		info.DownloadURL = fmt.Sprintf("%s/%s/%s", strings.TrimRight(githubDownloadBaseURL, "/"), tag, candidates[0])
	}
	return info, nil
}

// DownloadAndExtractGzip downloads a .gz mihomo binary archive, verifies SHA256 if provided,
// decompresses it safely into a temp executable file in destDir, and returns the temp file path.
func DownloadAndExtractGzip(
	ctx context.Context,
	client *http.Client,
	dlURL string,
	expectedSHA256 string,
	destDir string,
) (string, error) {
	if strings.TrimSpace(dlURL) == "" {
		return "", errors.New("缺少内核下载地址")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("创建内核目录失败: %w", err)
	}
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Minute}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", updaterUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载内核失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载内核返回 HTTP %d", resp.StatusCode)
	}

	archiveBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxCoreArchiveBytes+1))
	if err != nil {
		return "", fmt.Errorf("读取内核安装包失败: %w", err)
	}
	if len(archiveBytes) == 0 {
		return "", errors.New("下载的内核安装包为空")
	}
	if len(archiveBytes) > maxCoreArchiveBytes {
		return "", errors.New("内核安装包超出安全大小限制")
	}

	if expected := strings.ToLower(strings.TrimSpace(expectedSHA256)); expected != "" {
		sum := sha256.Sum256(archiveBytes)
		actual := hex.EncodeToString(sum[:])
		if actual != expected {
			return "", fmt.Errorf("内核安装包 SHA256 校验不匹配 (got %s)", actual[:12])
		}
	}

	gzReader, err := gzip.NewReader(bytes.NewReader(archiveBytes))
	if err != nil {
		return "", fmt.Errorf("解压内核 gzip 失败: %w", err)
	}
	defer gzReader.Close()

	tmp, err := os.CreateTemp(destDir, ".mihomo-upgrade-*")
	if err != nil {
		return "", fmt.Errorf("创建临时内核文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	written, err := io.Copy(tmp, io.LimitReader(gzReader, maxCoreBinaryBytes+1))
	if err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("写出解压后的内核失败: %w", err)
	}
	if written == 0 {
		_ = tmp.Close()
		return "", errors.New("解压后的内核文件为空")
	}
	if written > maxCoreBinaryBytes {
		_ = tmp.Close()
		return "", errors.New("解压后的内核文件超出大小限制")
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("设置内核可执行权限失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}

	cleanup = false
	return filepath.Clean(tmpPath), nil
}

func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "…"
}
