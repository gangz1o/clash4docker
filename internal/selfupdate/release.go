package selfupdate

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

const (
	DefaultRepo        = "gangz1o/clash4docker"
	EnvUpdateRepo      = "GLASH_UPDATE_REPO"
	updaterUserAgent   = "glash-self-updater/3.2"
	maxReleaseNotesLen = 2400
)

var (
	githubAPIBaseURL  = "https://api.github.com"
	githubWebBaseURL  = "https://github.com"
	semverExtractRe   = regexp.MustCompile(`v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)`)
	sha256HexRe       = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// SetEndpointsForTest overrides GitHub API/web base URLs in tests and returns a restore callback.
func SetEndpointsForTest(apiBase, webBase string) func() {
	prevAPI, prevWeb := githubAPIBaseURL, githubWebBaseURL
	githubAPIBaseURL = apiBase
	githubWebBaseURL = webBase
	return func() {
		githubAPIBaseURL = prevAPI
		githubWebBaseURL = prevWeb
	}
}

// ReleaseInfo describes the latest glash GitHub release and matched glashd binary asset.
type ReleaseInfo struct {
	Repo                 string    `json:"repo"`
	TagName              string    `json:"tagName"`
	HTMLURL              string    `json:"htmlUrl"`
	Body                 string    `json:"body,omitempty"`
	PublishedAt          time.Time `json:"publishedAt,omitzero"`
	AssetName            string    `json:"assetName,omitempty"`
	DownloadURL          string    `json:"downloadUrl,omitempty"`
	AssetSize            int64     `json:"assetSize,omitempty"`
	SHA256               string    `json:"sha256,omitempty"`
	ChecksumsURL         string    `json:"checksumsUrl,omitempty"`
	RequiresImageRebuild bool      `json:"requiresImageRebuild,omitempty"`
	CheckSource          string    `json:"checkSource"` // "github-api" | "github-redirect" | "github-mirror"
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

// EffectiveRepo returns the GitHub owner/repo used for glash self-update checks.
func EffectiveRepo() string {
	if env := strings.Trim(strings.TrimSpace(os.Getenv(EnvUpdateRepo)), "/"); env != "" && strings.Count(env, "/") == 1 {
		return env
	}
	return DefaultRepo
}

// NormalizeVersion normalizes strings like "3.2.0", "v3.2.0", "3.8.0-desktop", "3.8.0-android",
// or "glashd v3.2.0 (linux/amd64)" to "v3.2.0" (stripping platform flavor tags while preserving
// real semver prerelease suffixes such as "-rc.1" or "-beta.2").
func NormalizeVersion(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if m := semverExtractRe.FindStringSubmatch(trimmed); len(m) >= 2 {
		v := m[1]
		lower := strings.ToLower(v)
		for _, suffix := range []string{"-desktop", "-android"} {
			if strings.HasSuffix(lower, suffix) {
				v = v[:len(v)-len(suffix)]
				break
			}
		}
		return "v" + v
	}
	return trimmed
}

// CompareVersions compares two semver strings, returning (-1, 0, 1) and whether both parsed cleanly.
func CompareVersions(a, b string) (int, bool) {
	return mihomo.CompareVersions(NormalizeVersion(a), NormalizeVersion(b))
}

// ArchSuffix maps Go GOOS/GOARCH to the release asset platform token.
func ArchSuffix(goos, goarch string) string {
	switch goos {
	case "linux":
		switch goarch {
		case "amd64":
			return "linux-amd64"
		case "arm64":
			return "linux-arm64"
		case "arm":
			return "linux-armv7"
		}
	case "darwin":
		switch goarch {
		case "arm64":
			return "darwin-arm64"
		case "amd64":
			return "darwin-amd64"
		}
	}
	return ""
}

// AssetCandidates returns preferred glashd release archive filenames for (goos, goarch, tag).
func AssetCandidates(goos, goarch, tag string) []string {
	plat := ArchSuffix(goos, goarch)
	if plat == "" || strings.TrimSpace(tag) == "" {
		return nil
	}
	norm := NormalizeVersion(tag)
	plain := strings.TrimPrefix(norm, "v")
	out := []string{
		fmt.Sprintf("glashd-%s-%s.gz", plat, norm),
	}
	if plain != "" && plain != norm {
		out = append(out, fmt.Sprintf("glashd-%s-%s.gz", plat, plain))
	}
	out = append(out, fmt.Sprintf("glashd-%s.gz", plat))
	return out
}

// CheckLatestRelease checks GitHub Releases for repo with API -> redirect -> mirror fallback
// targeting standalone server glashd binaries.
func CheckLatestRelease(ctx context.Context, client *http.Client, repo, goos, goarch, githubMirror string) (ReleaseInfo, error) {
	return CheckLatestReleaseForTarget(ctx, client, repo, TargetServer, goos, goarch, githubMirror)
}

// CheckLatestReleaseForTarget checks GitHub Releases and matches the appropriate release asset
// for server (glashd), desktop client (.dmg/.exe/.zip/.AppImage/.deb), or Android client (.apk).
func CheckLatestReleaseForTarget(
	ctx context.Context,
	client *http.Client,
	repo string,
	target TargetKind,
	goos string,
	goarch string,
	githubMirror string,
) (ReleaseInfo, error) {
	if strings.TrimSpace(repo) == "" {
		repo = EffectiveRepo()
	}
	if target == "" {
		target = TargetServer
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	info, apiErr := checkReleaseViaAPI(ctx, client, repo, target, goos, goarch)
	if apiErr == nil {
		return info, nil
	}

	webLatest := fmt.Sprintf("%s/%s/releases/latest", strings.TrimRight(githubWebBaseURL, "/"), repo)
	if fb, fbErr := checkReleaseViaRedirect(ctx, client, repo, webLatest, target, goos, goarch, "github-redirect"); fbErr == nil {
		return fb, nil
	} else {
		if mirrored := netutil.ApplyGithubMirror(webLatest, githubMirror); mirrored != webLatest {
			if mInfo, mErr := checkReleaseViaRedirect(ctx, client, repo, mirrored, target, goos, goarch, "github-mirror"); mErr == nil {
				return mInfo, nil
			}
		}
		return ReleaseInfo{}, fmt.Errorf("检测 glash 最新版本失败: %w（备用检测也失败: %v）", apiErr, fbErr)
	}
}

func checkReleaseViaAPI(ctx context.Context, client *http.Client, repo string, target TargetKind, goos, goarch string) (ReleaseInfo, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(githubAPIBaseURL, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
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
		return ReleaseInfo{}, fmt.Errorf("解析 glash Release 数据失败: %w", err)
	}
	tag := strings.TrimSpace(payload.TagName)
	if tag == "" {
		return ReleaseInfo{}, errors.New("GitHub Release 缺少 tag_name")
	}

	body := strings.TrimSpace(payload.Body)
	info := ReleaseInfo{
		Repo:                 repo,
		TagName:              NormalizeVersion(tag),
		HTMLURL:              strings.TrimSpace(payload.HTMLURL),
		Body:                 truncateRunes(body, maxReleaseNotesLen),
		PublishedAt:          payload.PublishedAt,
		RequiresImageRebuild: detectImageRebuildHint(body),
		CheckSource:          "github-api",
	}

	for _, asset := range payload.Assets {
		if strings.EqualFold(asset.Name, "checksums.txt") && asset.BrowserDownloadURL != "" {
			info.ChecksumsURL = asset.BrowserDownloadURL
			break
		}
	}

	if matched, ok := matchReleaseAsset(payload.Assets, target, goos, goarch, tag); ok {
		info.AssetName = matched.Name
		info.DownloadURL = matched.BrowserDownloadURL
		info.AssetSize = matched.Size
		if strings.HasPrefix(strings.ToLower(matched.Digest), "sha256:") {
			digest := strings.ToLower(strings.TrimSpace(matched.Digest[len("sha256:"):]))
			if sha256HexRe.MatchString(digest) {
				info.SHA256 = digest
			}
		}
	}
	return info, nil
}

func checkReleaseViaRedirect(ctx context.Context, client *http.Client, repo, targetURL string, target TargetKind, goos, goarch, source string) (ReleaseInfo, error) {
	noRedirectClient := *client
	noRedirectClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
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
	rawTag := strings.TrimSpace(path.Base(strings.Split(loc, "?")[0]))
	if rawTag == "" || rawTag == "latest" || rawTag == "releases" {
		return ReleaseInfo{}, fmt.Errorf("无法从 %q 提取版本号", loc)
	}

	dlBase := fmt.Sprintf("%s/%s/releases/download/%s", strings.TrimRight(githubWebBaseURL, "/"), repo, rawTag)
	info := ReleaseInfo{
		Repo:         repo,
		TagName:      NormalizeVersion(rawTag),
		HTMLURL:      fmt.Sprintf("%s/%s/releases/tag/%s", strings.TrimRight(githubWebBaseURL, "/"), repo, rawTag),
		ChecksumsURL: dlBase + "/checksums.txt",
		CheckSource:  source,
	}
	if target == TargetServer {
		if candidates := AssetCandidates(goos, goarch, rawTag); len(candidates) > 0 {
			info.AssetName = candidates[0]
			info.DownloadURL = dlBase + "/" + candidates[0]
		}
	}
	return info, nil
}

// FetchChecksumForAsset fetches a sha256sum-style checksums.txt and returns the hex digest for assetName.
func FetchChecksumForAsset(ctx context.Context, client *http.Client, checksumsURL, assetName string) (string, error) {
	if strings.TrimSpace(checksumsURL) == "" || strings.TrimSpace(assetName) == "" {
		return "", nil
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumsURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", updaterUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksums.txt HTTP %d", resp.StatusCode)
	}
	return ParseChecksum(io.LimitReader(resp.Body, 512*1024), assetName), nil
}

// ParseChecksum parses sha256sum lines (`<64-hex>  <filename>`) and returns the matching lowercase digest.
func ParseChecksum(r io.Reader, assetName string) string {
	target := strings.TrimSpace(assetName)
	if target == "" {
		return ""
	}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[1], "*")
		name = path.Base(name)
		if name == target && sha256HexRe.MatchString(hash) {
			return hash
		}
	}
	return ""
}

// TriggerWatchtower sends a Watchtower HTTP API /v1/update request to trigger a full Docker image pull & recreate.
func TriggerWatchtower(ctx context.Context, client *http.Client, rawURL, token string) error {
	endpoint, err := NormalizeWatchtowerURL(rawURL)
	if err != nil {
		return err
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", updaterUserAgent)
	if tok := strings.TrimSpace(token); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求 Watchtower 失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	msg := strings.TrimSpace(string(body))
	if msg != "" {
		return fmt.Errorf("Watchtower 返回 HTTP %d: %s", resp.StatusCode, msg)
	}
	return fmt.Errorf("Watchtower 返回 HTTP %d", resp.StatusCode)
}

// NormalizeWatchtowerURL ensures a Watchtower base URL points to /v1/update.
func NormalizeWatchtowerURL(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", errors.New("未配置 Watchtower 地址")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("无效的 Watchtower 地址: %q", rawURL)
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/v1/update"
	}
	return u.String(), nil
}

func detectImageRebuildHint(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(lower, "requires-image-rebuild") ||
		strings.Contains(lower, "[image-rebuild]") ||
		strings.Contains(lower, "需重建镜像")
}

func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "…"
}
