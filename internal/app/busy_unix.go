//go:build unix

package app

import (
	"errors"
	"syscall"
)

func isTextFileBusy(err error) bool {
	return errors.Is(err, syscall.ETXTBSY) || errors.Is(err, syscall.EBUSY)
}
