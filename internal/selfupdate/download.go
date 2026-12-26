package selfupdate

import (
	"compress/gzip"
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

const (
	maxAppArchiveBytes = 128 * 1024 * 1024
	maxAppBinaryBytes  = 200 * 1024 * 1024
)

// DownloadAndExtractGzip streams a .gz glashd release archive to disk, optionally verifies SHA256,
// extracts the executable binary into a temp file inside destDir, and returns its path.
func DownloadAndExtractGzip(
	ctx context.Context,
	client *http.Client,
	dlURL string,
	expectedSHA256 string,
	destDir string,
) (string, error) {
	if strings.TrimSpace(dlURL) == "" {
		return "", errors.New("缺少 glashd 下载地址")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("创建 glashd 目录失败: %w", err)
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
		return "", fmt.Errorf("下载 glashd 失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", errors.New("该 Release 未找到对应架构的独立 glashd 安装包（404），请使用 Watchtower 或 Docker 镜像更新")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载 glashd 返回 HTTP %d", resp.StatusCode)
	}

	gzTmp, err := os.CreateTemp(destDir, ".glashd-archive-*.gz")
	if err != nil {
		return "", fmt.Errorf("创建临时压缩文件失败: %w", err)
	}
	gzTmpPath := gzTmp.Name()
	defer func() {
		_ = gzTmp.Close()
		_ = os.Remove(gzTmpPath)
	}()

	hasher := sha256.New()
	archiveBytes, err := io.Copy(gzTmp, io.TeeReader(io.LimitReader(resp.Body, maxAppArchiveBytes+1), hasher))
	if err != nil {
		return "", fmt.Errorf("读取 glashd 安装包失败: %w", err)
	}
	if archiveBytes == 0 {
		return "", errors.New("下载的 glashd 安装包为空")
	}
	if archiveBytes > maxAppArchiveBytes {
		return "", errors.New("glashd 安装包超出安全大小限制")
	}

	if expected := strings.ToLower(strings.TrimSpace(expectedSHA256)); expected != "" {
		actual := hex.EncodeToString(hasher.Sum(nil))
		if actual != expected {
			return "", fmt.Errorf("glashd 安装包 SHA256 校验不匹配 (got %s)", actual[:12])
		}
	}

	if _, err := gzTmp.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("重置压缩流失败: %w", err)
	}

	gzReader, err := gzip.NewReader(gzTmp)
	if err != nil {
		return "", fmt.Errorf("解压 glashd gzip 失败: %w", err)
	}
	defer gzReader.Close()

	tmp, err := os.CreateTemp(destDir, ".glashd-upgrade-*")
	if err != nil {
		return "", fmt.Errorf("创建临时 glashd 文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	written, err := io.Copy(tmp, io.LimitReader(gzReader, maxAppBinaryBytes+1))
	if err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("写出解压后的 glashd 失败: %w", err)
	}
	if written == 0 {
		_ = tmp.Close()
		return "", errors.New("解压后的 glashd 文件为空")
	}
	if written > maxAppBinaryBytes {
		_ = tmp.Close()
		return "", errors.New("解压后的 glashd 文件超出大小限制")
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("设置 glashd 可执行权限失败: %w", err)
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
