//go:build unix && !linux

package mihomo

import (
	"os"
	"os/exec"
	"syscall"
)

const needsLockedSpawnThread = false

func configureChildProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func terminateProcessGroup(proc *os.Process, graceful bool) {
	if proc == nil {
		return
	}
	sig := syscall.SIGTERM
	if !graceful {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(-proc.Pid, sig); err != nil {
		_ = proc.Signal(sig)
	}
}
