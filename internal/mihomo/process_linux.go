//go:build linux

package mihomo

import (
	"os"
	"os/exec"
	"syscall"
)

// On Linux (and Android, which implies the linux build tag), Pdeathsig fires when
// the OS thread that spawned the child exits. Supervisor locks the spawning/waiting
// goroutine to its OS thread until cmd.Wait() returns so Pdeathsig never fires early.
const needsLockedSpawnThread = true

func configureChildProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid:   true,
		Pdeathsig: syscall.SIGKILL,
	}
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
