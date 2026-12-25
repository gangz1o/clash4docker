package compiler

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"
)

// RunHooks executes executable scripts in hooksDir in lexicographical order
// with candidatePath as $1, preserving v2 post-subscription hook semantics.
func RunHooks(ctx context.Context, hooksDir, candidatePath string) (int, error) {
	if hooksDir == "" {
		return 0, nil
	}
	entries, err := os.ReadDir(hooksDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("read hooks dir: %w", err)
	}

	var scripts []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.Mode()&0o111 != 0 {
			scripts = append(scripts, filepath.Join(hooksDir, entry.Name()))
		}
	}
	sort.Strings(scripts)

	for _, script := range scripts {
		runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		cmd := exec.CommandContext(runCtx, script, candidatePath)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			return 0, fmt.Errorf("hook %s 执行失败: %w (%s)", filepath.Base(script), err, string(out))
		}
	}
	return len(scripts), nil
}
