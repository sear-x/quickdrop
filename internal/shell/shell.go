// Package shell opens folders and reveals received files in the OS file manager.
package shell

// Opener opens the drop directory or reveals a specific received file in the file manager.
type Opener interface {
	OpenFolder(dir string) error
	RevealFile(path, fallbackDir string) error
}
