//go:build windows

package mihomo

import (
	"os"
	"os/exec"
	"syscall"
)

const needsLockedSpawnThread = false

func configureChildProcess(cmd *exec.Cmd) {
	// Keep mihomo.exe from flashing a console window on Windows desktops.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func terminateProcessGroup(proc *os.Process, _ bool) {
	if proc == nil {
		return
	}
	_ = proc.Kill()
}
