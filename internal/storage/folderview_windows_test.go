//go:build windows

package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestWindowsPicturesFolderView(t *testing.T) {
	dir := testTempDir(t)
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	current := time.Date(2026, 12, 7, 14, 5, 9, 0, time.UTC)
	store.now = func() time.Time { return current }

	item, err := store.SaveFile("photo.jpg", "image/jpeg", bytes.NewBufferString("jpg"))
	if err != nil {
		t.Fatalf("SaveFile: %v", err)
	}

	dayDir := filepath.Dir(item.Path)
	monthDir := filepath.Dir(dayDir)
	iniPath := filepath.Join(dayDir, "desktop.ini")

	rawINI, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatalf("ReadFile(desktop.ini): %v", err)
	}
	if string(rawINI) != picturesDesktopINI {
		t.Fatalf("desktop.ini = %q, want %q", string(rawINI), picturesDesktopINI)
	}

	iniPtr, err := windows.UTF16PtrFromString(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	iniAttrs, err := windows.GetFileAttributes(iniPtr)
	if err != nil {
		t.Fatalf("GetFileAttributes(desktop.ini): %v", err)
	}
	if iniAttrs&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM) != (windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM) {
		t.Fatalf("desktop.ini attrs = %#x, want HIDDEN|SYSTEM", iniAttrs)
	}
	if iniAttrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
		t.Fatalf("desktop.ini attrs = %#x, did not expect READONLY", iniAttrs)
	}

	dayPtr, err := windows.UTF16PtrFromString(dayDir)
	if err != nil {
		t.Fatal(err)
	}
	dayAttrs, err := windows.GetFileAttributes(dayPtr)
	if err != nil {
		t.Fatalf("GetFileAttributes(dayDir): %v", err)
	}
	if dayAttrs&windows.FILE_ATTRIBUTE_READONLY == 0 {
		t.Fatalf("dayDir attrs = %#x, want READONLY", dayAttrs)
	}

	if _, err := os.Stat(filepath.Join(monthDir, "desktop.ini")); !os.IsNotExist(err) {
		t.Fatalf("monthDir should not contain desktop.ini, stat err = %v", err)
	}

	// SaveNote on a new day also configures Pictures folder view.
	current = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	noteItem, err := store.SaveNote("hello")
	if err != nil {
		t.Fatalf("SaveNote: %v", err)
	}
	noteDayDir := filepath.Dir(noteItem.Path)
	if _, err := os.Stat(filepath.Join(noteDayDir, "desktop.ini")); err != nil {
		t.Fatalf("expected desktop.ini in note day folder: %v", err)
	}

	// Pre-existing custom desktop.ini must not be overwritten, while folder gets READONLY.
	customDay := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return customDay }
	customDayDir := store.dayDir(customDay)
	if err := os.MkdirAll(customDayDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const customINI = "[ViewState]\r\nFolderType=Generic\r\n"
	customINIPath := filepath.Join(customDayDir, "desktop.ini")
	if err := os.WriteFile(customINIPath, []byte(customINI), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := store.SaveFile("custom.jpg", "image/jpeg", bytes.NewBufferString("jpg")); err != nil {
		t.Fatalf("SaveFile with custom desktop.ini: %v", err)
	}
	gotCustom, err := os.ReadFile(customINIPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotCustom) != customINI {
		t.Fatalf("custom desktop.ini overwritten: got %q, want %q", string(gotCustom), customINI)
	}
	customDayPtr, err := windows.UTF16PtrFromString(customDayDir)
	if err != nil {
		t.Fatal(err)
	}
	customDayAttrs, err := windows.GetFileAttributes(customDayPtr)
	if err != nil {
		t.Fatal(err)
	}
	if customDayAttrs&windows.FILE_ATTRIBUTE_READONLY == 0 {
		t.Fatalf("customDayDir attrs = %#x, want READONLY", customDayAttrs)
	}
}
