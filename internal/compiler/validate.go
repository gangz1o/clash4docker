package compiler

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var htmlPrefixRe = regexp.MustCompile(`(?i)^\s*(<!doctype\s+html|<html)`)

// ValidateSource checks that a raw subscription or profile is valid non-HTML YAML
// containing proxies or proxy-providers (ports/groups/rules may be synthesized at compile time).
func ValidateSource(raw []byte) error {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return fmt.Errorf("配置文件为空")
	}
	if htmlPrefixRe.Match(trimmed) {
		return fmt.Errorf("内容为 HTML 页面，不是有效的 Mihomo YAML 配置")
	}

	_, root, err := parseMappingDoc(raw)
	if err != nil {
		return err
	}

	_, hasProxiesIdx := findMapValue(root, "proxies")
	_, hasProvidersIdx := findMapValue(root, "proxy-providers")
	if hasProxiesIdx < 0 && hasProvidersIdx < 0 {
		return fmt.Errorf("配置文件缺少 proxies 或 proxy-providers 字段")
	}
	return nil
}

// ValidateBasic checks that the compiled config is valid non-HTML Mihomo YAML with
// at least one proxy port and proxies or proxy-providers.
func ValidateBasic(raw []byte) error {
	if err := ValidateSource(raw); err != nil {
		return err
	}
	_, root, err := parseMappingDoc(raw)
	if err != nil {
		return err
	}
	if !hasAnyProxyPort(root) {
		return fmt.Errorf("配置文件缺少代理端口字段（port / socks-port / mixed-port）")
	}
	return nil
}

// ValidateWithMihomo runs `mihomo -t -d <configDir> -f <candidatePath>`.
func ValidateWithMihomo(ctx context.Context, mihomoBin, configDir, candidatePath, safePaths string) error {
	if mihomoBin == "" {
		return nil
	}
	info, err := os.Stat(mihomoBin)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return nil
	}

	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, mihomoBin, "-t", "-d", configDir, "-f", candidatePath)
	env := os.Environ()
	if safePaths != "" {
		env = append(env, "SAFE_PATHS="+safePaths)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("Mihomo 校验未通过: %s", msg)
	}
	return nil
}

// ValidateBytesWithMihomo writes bytes to a temp file and validates with ValidateBasic + mihomo -t.
func ValidateBytesWithMihomo(ctx context.Context, mihomoBin, configDir string, raw []byte, safePaths string) error {
	if err := ValidateBasic(raw); err != nil {
		return err
	}
	tmpDir := configDir
	if _, err := os.Stat(tmpDir); err != nil {
		tmpDir = os.TempDir()
	}
	tmp, err := os.CreateTemp(tmpDir, ".glash-validate-*.yaml")
	if err != nil {
		tmp, err = os.CreateTemp(os.TempDir(), ".glash-validate-*.yaml")
		if err != nil {
			return err
		}
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	absDir, _ := filepath.Abs(configDir)
	return ValidateWithMihomo(ctx, mihomoBin, absDir, tmpPath, safePaths)
}
