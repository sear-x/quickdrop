//go:build windows

package storage

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const picturesDesktopINI = "[ViewState]\r\nMode=\r\nVid=\r\nFolderType=Pictures\r\n"

// configurePicturesFolder writes standard desktop.ini (FolderType=Pictures) and sets
// Explorer-required attributes without touching the Windows Registry.
func configurePicturesFolder(dir string) error {
	iniPath := filepath.Join(dir, "desktop.ini")
	f, err := os.OpenFile(iniPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err == nil {
		_, writeErr := f.WriteString(picturesDesktopINI)
		closeErr := f.Close()
		if writeErr != nil {
			_ = os.Remove(iniPath)
			return writeErr
		}
		if closeErr != nil {
			_ = os.Remove(iniPath)
			return closeErr
		}

		iniPtr, err := windows.UTF16PtrFromString(iniPath)
		if err != nil {
			return err
		}
		if err := windows.SetFileAttributes(iniPtr, windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrExist) {
		return err
	}

	dirPtr, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	attrs, err := windows.GetFileAttributes(dirPtr)
	if err != nil {
		return err
	}
	if attrs&windows.FILE_ATTRIBUTE_READONLY == 0 {
		if err := windows.SetFileAttributes(dirPtr, attrs|windows.FILE_ATTRIBUTE_READONLY); err != nil {
			return err
		}
	}
	return nil
}
