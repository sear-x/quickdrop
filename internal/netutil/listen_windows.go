//go:build windows

package netutil

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

func isPortUnavailableError(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == windows.WSAEADDRINUSE || errno == windows.WSAEACCES
	}
	return false
}
