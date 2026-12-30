//go:build !unix && !windows

package mihomo

import (
	"os"
	"os/exec"
)

const needsLockedSpawnThread = false

func configureChildProcess(_ *exec.Cmd) {}

func terminateProcessGroup(proc *os.Process, _ bool) {
	if proc == nil {
		return
	}
	_ = proc.Kill()
}
