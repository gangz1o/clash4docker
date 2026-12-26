//go:build unix

package selfupdate

import "syscall"

// ExecReplace replaces the current process image in place while preserving PID (ideal under tini/systemd).
func ExecReplace(binPath string, argv []string, env []string) error {
	return syscall.Exec(binPath, argv, env)
}
