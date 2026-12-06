//go:build !windows

package shell

import "errors"

type unsupportedOpener struct{}

// NewSystemOpener returns a stub Opener on non-Windows platforms.
func NewSystemOpener() Opener {
	return unsupportedOpener{}
}

func (unsupportedOpener) OpenFolder(string) error {
	return errors.New("opening Explorer folders is only supported on Windows")
}

func (unsupportedOpener) RevealFile(string, string) error {
	return errors.New("revealing files in Explorer is only supported on Windows")
}
