package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TargetKind selects which GitHub Release artifact family CheckLatestReleaseForTarget matches.
type TargetKind string

const (
	TargetServer  TargetKind = "server"
	TargetDesktop TargetKind = "desktop-app"
	TargetAndroid TargetKind = "android-apk"

	maxClientAssetBytes = 256 * 1024 * 1024
)

type releaseAsset = struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
}

func matchReleaseAsset(assets []releaseAsset, target TargetKind, goos, goarch, tag string) (releaseAsset, bool) {
	switch target {
	case TargetDesktop:
		return matchDesktopAsset(assets, goos, goarch)
	case TargetAndroid:
		return matchAndroidAsset(assets, goarch)
	default:
		candidates := AssetCandidates(goos, goarch, tag)
		for _, want := range candidates {
			for _, asset := range assets {
				if asset.Name == want && asset.BrowserDownloadURL != "" {
					return asset, true
				}
			}
		}
		return releaseAsset{}, false
	}
}

func isServerOrRouterArtifact(lower string) bool {
	if strings.HasPrefix(lower, "glashd-") || strings.HasPrefix(lower, "glash_") || strings.HasPrefix(lower, "luci-app-") {
		return true
	}
	for _, kw := range []string{"openwrt", "merlin", "koolcenter", "checksums", ".sha256", ".ipk"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func matchDesktopAsset(assets []releaseAsset, goos, goarch string) (releaseAsset, bool) {
	bestScore := -1
	var best releaseAsset

	for _, asset := range assets {
		if asset.BrowserDownloadURL == "" {
			continue
		}
		lower := strings.ToLower(strings.TrimSpace(asset.Name))
		if lower == "" || isServerOrRouterArtifact(lower) || strings.Contains(lower, "android") || strings.HasSuffix(lower, ".apk") {
			continue
		}
		score := scoreDesktopAsset(lower, goos, goarch)
		if score > bestScore {
			bestScore = score
			best = asset
		}
	}
	if bestScore < 0 {
		return releaseAsset{}, false
	}
	return best, true
}

func scoreDesktopAsset(lower, goos, goarch string) int {
	archMatch, archConflict := matchDesktopArch(lower, goarch)
	if archConflict {
		return -1
	}

	switch goos {
	case "darwin":
		if strings.Contains(lower, "windows") || strings.Contains(lower, "win64") || strings.Contains(lower, "linux") {
			return -1
		}
		extScore := -1
		switch {
		case strings.HasSuffix(lower, ".dmg"):
			extScore = 100
		case strings.HasSuffix(lower, ".pkg"):
			extScore = 80
		case strings.HasSuffix(lower, ".zip") && (strings.Contains(lower, "darwin") || strings.Contains(lower, "macos") || strings.Contains(lower, "mac")):
			extScore = 50
		default:
			return -1
		}
		if archMatch {
			return extScore + 30
		}
		if strings.Contains(lower, "universal") {
			return extScore + 15
		}
		return extScore

	case "windows":
		if strings.Contains(lower, "darwin") || strings.Contains(lower, "macos") || strings.Contains(lower, "linux") {
			return -1
		}
		extScore := -1
		switch {
		case strings.HasSuffix(lower, ".exe"):
			extScore = 100
			if strings.Contains(lower, "setup") || strings.Contains(lower, "installer") {
				extScore += 10
			}
		case strings.HasSuffix(lower, ".msi"):
			extScore = 95
		case strings.HasSuffix(lower, ".zip") && (strings.Contains(lower, "windows") || strings.Contains(lower, "win")):
			extScore = 60
		default:
			return -1
		}
		if archMatch {
			return extScore + 30
		}
		return extScore

	case "linux":
		if strings.Contains(lower, "darwin") || strings.Contains(lower, "macos") || strings.Contains(lower, "windows") {
			return -1
		}
		extScore := -1
		switch {
		case strings.HasSuffix(lower, ".appimage"):
			extScore = 100
		case strings.HasSuffix(lower, ".deb"):
			extScore = 85
		case strings.HasSuffix(lower, ".rpm"):
			extScore = 75
		case strings.HasSuffix(lower, ".tar.gz") && (strings.Contains(lower, "desktop") || strings.Contains(lower, "linux")):
			extScore = 50
		default:
			return -1
		}
		if archMatch {
			return extScore + 30
		}
		return extScore
	default:
		return -1
	}
}

func matchDesktopArch(lower, goarch string) (matched bool, conflict bool) {
	isARM64 := strings.Contains(lower, "arm64") || strings.Contains(lower, "aarch64")
	isAMD64 := strings.Contains(lower, "amd64") || strings.Contains(lower, "x86_64") || strings.Contains(lower, "x64")
	switch goarch {
	case "arm64":
		return isARM64, isAMD64 && !isARM64
	case "amd64":
		return isAMD64, isARM64 && !isAMD64
	default:
		return false, false
	}
}

func matchAndroidAsset(assets []releaseAsset, goarch string) (releaseAsset, bool) {
	bestScore := -1
	var best releaseAsset

	for _, asset := range assets {
		if asset.BrowserDownloadURL == "" {
			continue
		}
		lower := strings.ToLower(strings.TrimSpace(asset.Name))
		if !strings.HasSuffix(lower, ".apk") {
			continue
		}
		// Strictly exclude OpenWrt / Alpine apk packages (e.g. glash_3.8.0_aarch64_generic.apk, luci-app-glash_*.apk).
		if isServerOrRouterArtifact(lower) ||
			strings.Contains(lower, "linux") ||
			strings.Contains(lower, "alpine") ||
			strings.Contains(lower, "_aarch64") ||
			strings.Contains(lower, "_x86_64") ||
			strings.Contains(lower, "_arm_") {
			continue
		}
		isAndroidNamed := strings.Contains(lower, "android") ||
			strings.Contains(lower, "arm64-v8a") ||
			strings.Contains(lower, "armeabi-v7a") ||
			strings.Contains(lower, "universal")
		if !isAndroidNamed {
			continue
		}

		score := scoreAndroidAsset(lower, goarch)
		if score > bestScore {
			bestScore = score
			best = asset
		}
	}
	if bestScore < 0 {
		return releaseAsset{}, false
	}
	return best, true
}

func scoreAndroidAsset(lower, goarch string) int {
	hasArm64 := strings.Contains(lower, "arm64-v8a") || strings.Contains(lower, "arm64")
	hasArm32 := strings.Contains(lower, "armeabi-v7a") || strings.Contains(lower, "armv7")
	hasX8664 := strings.Contains(lower, "x86_64") || strings.Contains(lower, "amd64")
	hasUniversal := strings.Contains(lower, "universal")

	score := 50
	switch goarch {
	case "arm64":
		if hasArm64 {
			score = 100
		} else if hasUniversal || (!hasArm32 && !hasX8664) {
			score = 70
		} else {
			return -1
		}
	case "arm":
		if hasArm32 {
			score = 100
		} else if hasUniversal || (!hasArm64 && !hasX8664) {
			score = 70
		} else {
			return -1
		}
	case "amd64":
		if hasX8664 {
			score = 100
		} else if hasUniversal || (!hasArm64 && !hasArm32) {
			score = 70
		} else {
			return -1
		}
	}
	if strings.Contains(lower, "debug") {
		score -= 20
	}
	return score
}

// DownloadAssetFile streams a release installer or APK to destDir, optionally verifies SHA256,
// enforces size limits, and atomically writes the final file.
func DownloadAssetFile(
	ctx context.Context,
	client *http.Client,
	dlURL string,
	expectedSHA256 string,
	destDir string,
	fileName string,
) (string, error) {
	if strings.TrimSpace(dlURL) == "" {
		return "", errors.New("缺少安装包下载地址")
	}
	cleanName := filepath.Base(strings.TrimSpace(fileName))
	if cleanName == "" || cleanName == "." || cleanName == string(filepath.Separator) {
		return "", errors.New("安装包文件名无效")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("创建更新目录失败: %w", err)
	}
	finalPath := filepath.Join(destDir, cleanName)
	if expected := strings.ToLower(strings.TrimSpace(expectedSHA256)); expected != "" {
		if fileMatchesSHA256(finalPath, expected) {
			return filepath.Clean(finalPath), nil
		}
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", updaterUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载安装包失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", errors.New("未找到对应平台的安装包（404），请前往 GitHub Release 页面手动下载")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载安装包返回 HTTP %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp(destDir, ".glash-update-*.part")
	if err != nil {
		return "", fmt.Errorf("创建临时安装包失败: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	written, err := io.Copy(tmp, io.TeeReader(io.LimitReader(resp.Body, maxClientAssetBytes+1), hasher))
	if err != nil {
		return "", fmt.Errorf("读取安装包数据失败: %w", err)
	}
	if written == 0 {
		return "", errors.New("下载的安装包为空")
	}
	if written > maxClientAssetBytes {
		return "", errors.New("安装包体积超出安全限制（256 MB）")
	}
	if expected := strings.ToLower(strings.TrimSpace(expectedSHA256)); expected != "" {
		actual := hex.EncodeToString(hasher.Sum(nil))
		if actual != expected {
			return "", fmt.Errorf("安装包 SHA256 校验失败 (got %s)", actual[:12])
		}
	}
	if err := tmp.Sync(); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}

	_ = os.Remove(finalPath)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return "", fmt.Errorf("保存安装包失败: %w", err)
	}
	cleanup = false
	return filepath.Clean(finalPath), nil
}

func fileMatchesSHA256(path, expectedHex string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxClientAssetBytes {
		return false
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, maxClientAssetBytes+1)); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == expectedHex
}
