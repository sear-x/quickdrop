//go:build !windows

package clipboard

import "errors"

type unsupportedCopier struct{}

// NewSystemCopier returns a stub Copier on non-Windows platforms.
func NewSystemCopier() Copier {
	return unsupportedCopier{}
}

func (unsupportedCopier) CopyText(string) error {
	return errors.New("system clipboard copy is only supported on Windows")
}

func (unsupportedCopier) CopyImageFile(string) error {
	return errors.New("system clipboard copy is only supported on Windows")
}

func (unsupportedCopier) CopyFile(string) error {
	return errors.New("system clipboard copy is only supported on Windows")
}
