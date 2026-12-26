//go:build !unix

package selfupdate

import "errors"

// ExecReplace is unsupported on non-Unix platforms.
func ExecReplace(_ string, _ []string, _ []string) error {
	return errors.New("当前操作系统不支持原地热替换进程")
}
