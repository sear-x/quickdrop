//go:build !windows

package netutil

import (
	"errors"
	"syscall"
)

func isPortUnavailableError(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == syscall.EADDRINUSE
	}
	return false
}
