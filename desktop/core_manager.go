package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

//go:embed all:corebin
var embeddedCoreFS embed.FS

const (
	embeddedCoreArchivePath = "corebin/mihomo.gz"
	embeddedCoreSHA256Path  = "corebin/mihomo.gz.sha256"
	bundledStampFileName    = ".bundled.sha256"
	maxBundledCoreBytes     = 200 * 1024 * 1024
)

var coreCopyBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 32*1024)
		return &buf
	},
}

type bundledStamp struct {
	SrcSHA256 string
	BinSHA256 string
}

// prepareMihomoBinary resolves the mihomo executable path and, when a bundled core is present
// (either embedded inside the binary via corebin/mihomo.gz or placed in PathResources),
// seeds it into userDataDir/bin/mihomo so the app works offline out of the box while keeping
// the core writable for in-panel upgrades.
func prepareMihomoBinary(explicit, resourcesDir, userDataDir string) (binPath string, exists bool, source string) {
	binName := mihomoBinaryName()

	if p := strings.TrimSpace(explicit); p != "" {
		return p, isExecutableFile(p), "explicit"
	}

	managedPath := filepath.Join(userDataDir, "bin", binName)

	// 1. Prefer bundled core embedded inside the executable (self-contained single binary / .app).
	// Stream from embeddedCoreFS (checking a tiny .sha256 stamp first) to avoid copying ~22 MiB into Go heap
	// or faulting the embedded archive's .rodata pages on repeat launches.
	if present, seeded, err := seedManagedCoreFromEmbeddedFS(embeddedCoreFS, embeddedCoreArchivePath, embeddedCoreSHA256Path, managedPath); present {
		if err == nil {
			if seeded {
				log.Printf("[glash-desktop] 已从内置包释放 Mihomo 内核 -> %s", managedPath)
				memguard.ReleaseOSMemory()
			}
			return managedPath, true, "embedded"
		}
		log.Printf("[glash-desktop] 解压内置 Mihomo 内核失败: %v", err)
	}

	// 2. Next check sidecar binary inside app Resources dir (e.g. Glash.app/Contents/Resources/mihomo).
	if sidecar := findSidecarMihomo(resourcesDir, binName); sidecar != "" {
		if seeded, err := seedManagedCoreFromFile(sidecar, managedPath); err == nil {
			if seeded {
				log.Printf("[glash-desktop] 已从应用资源目录同步 Mihomo 内核 -> %s", managedPath)
				memguard.ReleaseOSMemory()
			}
			return managedPath, true, "resources"
		} else {
			log.Printf("[glash-desktop] 复制资源内核失败，将直接运行内置路径 %s: %v", sidecar, err)
			return sidecar, true, "resources-direct"
		}
	}

	// 3. Existing managed binary in userDataDir/bin/mihomo.
	if isExecutableFile(managedPath) {
		return managedPath, true, "managed"
	}

	// 4. Fallback to system PATH.
	if found, err := exec.LookPath(binName); err == nil && isExecutableFile(found) {
		return found, true, "path"
	}

	return managedPath, false, "missing"
}

func resolveGeodataDir(resourcesDir, userDataDir string) string {
	if strings.TrimSpace(resourcesDir) != "" {
		bundled := filepath.Join(resourcesDir, "geodata")
		if info, err := os.Stat(bundled); err == nil && info.IsDir() {
			return bundled
		}
	}
	return filepath.Join(userDataDir, "geodata")
}

func mihomoBinaryName() string {
	if runtime.GOOS == "windows" {
		return "mihomo.exe"
	}
	return "mihomo"
}

func findSidecarMihomo(resourcesDir, binName string) string {
	if strings.TrimSpace(resourcesDir) == "" {
		return ""
	}
	for _, c := range []string{
		filepath.Join(resourcesDir, binName),
		filepath.Join(resourcesDir, "bin", binName),
	} {
		if isExecutableFile(c) {
			return c
		}
	}
	return ""
}

// seedManagedCoreFromEmbeddedFS streams archivePath from fsys into targetPath without loading
// the full archive into Go heap. When shaPath contains a valid 64-char hex SHA-256 stamp,
// repeat launches compare the stamp without even opening/faulting archivePath.
func seedManagedCoreFromEmbeddedFS(fsys fs.FS, archivePath, shaPath, targetPath string) (present bool, seeded bool, err error) {
	info, statErr := fs.Stat(fsys, archivePath)
	if statErr != nil || info.IsDir() || info.Size() <= 0 {
		return false, false, nil
	}

	srcHash := readEmbeddedCoreSHA256(fsys, shaPath)
	if srcHash == "" {
		srcHash, err = streamFSFileSHA256(fsys, archivePath)
		if err != nil {
			return true, false, fmt.Errorf("计算内置内核摘要失败: %w", err)
		}
	}

	need, err := shouldSeedManagedCore(targetPath, srcHash)
	if err != nil || !need {
		return true, false, err
	}

	f, err := fsys.Open(archivePath)
	if err != nil {
		return true, false, fmt.Errorf("打开内置内核压缩包失败: %w", err)
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return true, false, fmt.Errorf("打开内置内核 gzip 流失败: %w", err)
	}
	defer gzr.Close()

	binHash, err := writeExecutableAtomic(targetPath, io.LimitReader(gzr, maxBundledCoreBytes+1))
	if err != nil {
		return true, false, err
	}
	writeBundledStamp(filepath.Join(filepath.Dir(targetPath), bundledStampFileName), bundledStamp{
		SrcSHA256: srcHash,
		BinSHA256: binHash,
	})
	return true, true, nil
}

func readEmbeddedCoreSHA256(fsys fs.FS, shaPath string) string {
	if strings.TrimSpace(shaPath) == "" {
		return ""
	}
	f, err := fsys.Open(shaPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 256))
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return ""
	}
	candidate := strings.ToLower(strings.TrimSpace(fields[0]))
	if len(candidate) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(candidate); err != nil {
		return ""
	}
	return candidate
}

func streamFSFileSHA256(fsys fs.FS, path string) (string, error) {
	f, err := fsys.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return streamSHA256(f)
}

func streamSHA256(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := copyPooled(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyPooled(dst io.Writer, src io.Reader) (int64, error) {
	bufPtr := coreCopyBufPool.Get().(*[]byte)
	defer coreCopyBufPool.Put(bufPtr)
	return io.CopyBuffer(dst, src, *bufPtr)
}

// seedManagedCoreFromGzip extracts gzBytes into targetPath if targetPath is missing
// or if the bundled archive updated while the user had not customized targetPath.
func seedManagedCoreFromGzip(gzBytes []byte, targetPath string) (seeded bool, err error) {
	srcHash := sha256Hex(gzBytes)
	need, err := shouldSeedManagedCore(targetPath, srcHash)
	if err != nil || !need {
		return false, err
	}

	gzr, err := gzip.NewReader(bytes.NewReader(gzBytes))
	if err != nil {
		return false, fmt.Errorf("打开内置内核 gzip 流失败: %w", err)
	}
	defer gzr.Close()

	binHash, err := writeExecutableAtomic(targetPath, io.LimitReader(gzr, maxBundledCoreBytes+1))
	if err != nil {
		return false, err
	}
	writeBundledStamp(filepath.Join(filepath.Dir(targetPath), bundledStampFileName), bundledStamp{
		SrcSHA256: srcHash,
		BinSHA256: binHash,
	})
	return true, nil
}

// seedManagedCoreFromFile copies an executable sidecar file into targetPath with the same anti-clobber rules.
func seedManagedCoreFromFile(srcPath, targetPath string) (seeded bool, err error) {
	srcHash, err := fileSHA256(srcPath)
	if err != nil {
		return false, err
	}
	need, err := shouldSeedManagedCore(targetPath, srcHash)
	if err != nil || !need {
		return false, err
	}

	f, err := os.Open(srcPath)
	if err != nil {
		return false, err
	}
	defer f.Close()

	binHash, err := writeExecutableAtomic(targetPath, io.LimitReader(f, maxBundledCoreBytes+1))
	if err != nil {
		return false, err
	}
	writeBundledStamp(filepath.Join(filepath.Dir(targetPath), bundledStampFileName), bundledStamp{
		SrcSHA256: srcHash,
		BinSHA256: binHash,
	})
	return true, nil
}

func shouldSeedManagedCore(targetPath, bundledSrcHash string) (bool, error) {
	if !isExecutableFile(targetPath) {
		return true, nil
	}
	stampPath := filepath.Join(filepath.Dir(targetPath), bundledStampFileName)
	prev := readBundledStamp(stampPath)
	if prev.SrcSHA256 == bundledSrcHash {
		// Already seeded from this exact bundled archive.
		return false, nil
	}
	if prev.BinSHA256 == "" {
		// Target binary already existed without our stamp (e.g. user-placed binary): do not overwrite.
		return false, nil
	}
	curHash, err := fileSHA256(targetPath)
	if err != nil {
		return false, err
	}
	// Only refresh automatically if the current binary still matches our previously seeded binary.
	// If the user upgraded or switched to Smart core inside the Web UI, preserve their choice.
	return curHash == prev.BinSHA256, nil
}

func writeExecutableAtomic(targetPath string, r io.Reader) (string, error) {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建内核目录失败: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".mihomo-seed-*")
	if err != nil {
		return "", fmt.Errorf("创建内核临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	h := sha256.New()
	n, err := copyPooled(tmp, io.TeeReader(r, h))
	if err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("写出内核文件失败: %w", err)
	}
	if n == 0 {
		_ = tmp.Close()
		return "", errors.New("内置内核文件为空")
	}
	if n > maxBundledCoreBytes {
		_ = tmp.Close()
		return "", errors.New("内置内核文件超出安全大小限制")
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
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return "", fmt.Errorf("替换内核文件失败: %w", err)
	}
	cleanup = false
	return hex.EncodeToString(h.Sum(nil)), nil
}

func readBundledStamp(path string) bundledStamp {
	raw, err := os.ReadFile(path)
	if err != nil {
		return bundledStamp{}
	}
	var st bundledStamp
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "src:"); ok {
			st.SrcSHA256 = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(line, "bin:"); ok {
			st.BinSHA256 = strings.TrimSpace(v)
		}
	}
	return st
}

func writeBundledStamp(path string, st bundledStamp) {
	content := fmt.Sprintf("src:%s\nbin:%s\n", st.SrcSHA256, st.BinSHA256)
	_ = os.WriteFile(path, []byte(content), 0o644)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return streamSHA256(f)
}

func isExecutableFile(p string) bool {
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}

// downloadOfficialMihomo fetches the latest official Mihomo core for the current platform
// and installs it atomically into targetPath (fallback when running unbundled dev mode).
func downloadOfficialMihomo(ctx context.Context, targetPath string) (mihomo.ReleaseInfo, error) {
	if strings.TrimSpace(targetPath) == "" {
		return mihomo.ReleaseInfo{}, errors.New("目标内核路径为空")
	}
	if len(mihomo.AssetCandidates(runtime.GOOS, runtime.GOARCH, "v0.0.0")) == 0 {
		return mihomo.ReleaseInfo{}, fmt.Errorf("当前平台 (%s/%s) 暂不支持自动下载官方 Mihomo 内核，请手动指定 --mihomo-bin", runtime.GOOS, runtime.GOARCH)
	}

	client := &http.Client{
		Transport: netutil.DirectTransport(),
		Timeout:   3 * time.Minute,
	}
	rel, err := mihomo.CheckLatestRelease(ctx, client, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return mihomo.ReleaseInfo{}, fmt.Errorf("查询最新 Mihomo 版本失败: %w", err)
	}
	if rel.DownloadURL == "" {
		return rel, fmt.Errorf("未找到适用于 %s/%s 的 Mihomo 发布资产", runtime.GOOS, runtime.GOARCH)
	}

	destDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return rel, fmt.Errorf("创建内核目录失败: %w", err)
	}

	tmpPath, err := mihomo.DownloadAndExtractGzip(ctx, client, rel.DownloadURL, rel.SHA256, destDir)
	if err != nil {
		return rel, err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return rel, fmt.Errorf("写入内核文件失败: %w", err)
	}
	return rel, nil
}

// listenPreferredLoopback binds preferredAddr first (keeping WKWebView origin & localStorage stable),
// and falls back to an ephemeral 127.0.0.1:0 port if preferredAddr is busy.
func listenPreferredLoopback(preferredAddr string) (net.Listener, string, error) {
	addr := strings.TrimSpace(preferredAddr)
	if addr == "" {
		addr = "127.0.0.1:19095"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil && addr != "127.0.0.1:0" {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return nil, "", err
	}
	return ln, ln.Addr().String(), nil
}

// pickFreeLoopbackAddr checks whether preferredAddr is available on loopback; if busy, allocates a free port.
func pickFreeLoopbackAddr(preferredAddr string) string {
	addr := strings.TrimSpace(preferredAddr)
	if addr != "" {
		if ln, err := net.Listen("tcp", addr); err == nil {
			actual := ln.Addr().String()
			_ = ln.Close()
			return actual
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return preferredAddr
	}
	actual := ln.Addr().String()
	_ = ln.Close()
	return actual
}
