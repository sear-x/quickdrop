package storage

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"
)

func testTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = os.Chmod(path, 0o755)
			}
			return nil
		})
	})
	return dir
}

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"../../secret/photo.jpg", "photo.jpg"},
		{`C:\Users\phone\DCIM\IMG_001.PNG`, "IMG_001.PNG"},
		{`bad<name>:file?.jpg`, "bad_name__file_.jpg"},
		{"CON.jpg", "_CON.jpg"},
		{"CON.foo.txt", "_CON.foo.txt"},
		{"NUL .bar.jpg", "_NUL .bar.jpg"},
		{"nul", "_nul"},
		{"desktop.ini", "_desktop.ini"},
		{"DESKTOP.INI", "_DESKTOP.INI"},
		{"desktop.ini ", "_desktop.ini"},
		{"trailing.dots... ", "trailing.dots"},
		{"...", ""},
		{"", ""},
	}

	for _, tc := range cases {
		got := SanitizeFilename(tc.raw)
		if got != tc.want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestSaveFileNoOverwriteAndFallback(t *testing.T) {
	dir := testTempDir(t)
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	fixedTime := time.Date(2026, 12, 7, 14, 5, 9, 0, time.UTC)
	store.now = func() time.Time { return fixedTime }
	expectedDayDir := filepath.Join(dir, "2026-12 Dec", "07 Mon")

	first, err := store.SaveFile("photo.jpg", "image/jpeg", bytes.NewBufferString("one"))
	if err != nil {
		t.Fatalf("first SaveFile: %v", err)
	}
	if first.Name != "photo.jpg" {
		t.Fatalf("first Name = %q, want photo.jpg", first.Name)
	}
	if first.Path != filepath.Join(expectedDayDir, "photo.jpg") {
		t.Fatalf("first Path = %q, want %q", first.Path, filepath.Join(expectedDayDir, "photo.jpg"))
	}

	second, err := store.SaveFile("photo.jpg", "image/jpeg", bytes.NewBufferString("two"))
	if err != nil {
		t.Fatalf("second SaveFile: %v", err)
	}
	if second.Name != "photo (2).jpg" {
		t.Fatalf("second Name = %q, want photo (2).jpg", second.Name)
	}
	if second.Path != filepath.Join(expectedDayDir, "photo (2).jpg") {
		t.Fatalf("second Path = %q, want %q", second.Path, filepath.Join(expectedDayDir, "photo (2).jpg"))
	}

	third, err := store.SaveFile("photo.jpg", "image/jpeg", bytes.NewBufferString("three"))
	if err != nil {
		t.Fatalf("third SaveFile: %v", err)
	}
	if third.Name != "photo (3).jpg" {
		t.Fatalf("third Name = %q, want photo (3).jpg", third.Name)
	}

	got1, err := os.ReadFile(first.Path)
	if err != nil || string(got1) != "one" {
		t.Fatalf("original file altered or unreadable: %q, err=%v", string(got1), err)
	}

	unnamed, err := store.SaveFile("", "image/png", bytes.NewBufferString("png-bytes"))
	if err != nil {
		t.Fatalf("unnamed SaveFile: %v", err)
	}
	if unnamed.Name != "photo-20261207-140509.png" {
		t.Fatalf("unnamed Name = %q, want photo-20261207-140509.png", unnamed.Name)
	}
	if unnamed.Path != filepath.Join(expectedDayDir, "photo-20261207-140509.png") {
		t.Fatalf("unnamed Path = %q, want %q", unnamed.Path, filepath.Join(expectedDayDir, "photo-20261207-140509.png"))
	}
}

func TestSaveFileDayRollover(t *testing.T) {
	dir := testTempDir(t)
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	current := time.Date(2026, 12, 7, 23, 59, 0, 0, time.UTC)
	store.now = func() time.Time { return current }

	day1, err := store.SaveFile("photo.jpg", "image/jpeg", bytes.NewBufferString("day1"))
	if err != nil {
		t.Fatalf("day1 SaveFile: %v", err)
	}

	current = time.Date(2026, 12, 8, 0, 1, 0, 0, time.UTC)
	day2, err := store.SaveFile("photo.jpg", "image/jpeg", bytes.NewBufferString("day2"))
	if err != nil {
		t.Fatalf("day2 SaveFile: %v", err)
	}

	want1 := filepath.Join(dir, "2026-12 Dec", "07 Mon", "photo.jpg")
	want2 := filepath.Join(dir, "2026-12 Dec", "08 Tue", "photo.jpg")
	if day1.Path != want1 || day1.Name != "photo.jpg" {
		t.Fatalf("day1 = (%q, %q), want (%q, photo.jpg)", day1.Path, day1.Name, want1)
	}
	if day2.Path != want2 || day2.Name != "photo.jpg" {
		t.Fatalf("day2 = (%q, %q), want (%q, photo.jpg)", day2.Path, day2.Name, want2)
	}
}

func TestSaveFileFailedWriteCleansUpEmptyDateDirs(t *testing.T) {
	dir := testTempDir(t)
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	store.now = func() time.Time {
		return time.Date(2026, 12, 7, 14, 5, 9, 0, time.UTC)
	}

	if _, err := store.SaveFile("broken.jpg", "image/jpeg", iotest.ErrReader(errors.New("read failed"))); err == nil {
		t.Fatal("expected SaveFile error for failing reader")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no empty dated directories left behind, found %d", len(entries))
	}
}

func TestSaveFileConcurrent(t *testing.T) {
	dir := testTempDir(t)
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	fixed := time.Date(2026, 12, 7, 14, 15, 16, 0, time.UTC)
	store.now = func() time.Time { return fixed }
	expectedDayDir := filepath.Join(dir, "2026-12 Dec", "07 Mon")

	const count = 20
	var wg sync.WaitGroup
	errs := make(chan error, count)
	items := make(chan SavedItem, count)

	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			payload := fmt.Sprintf("payload-%d", idx)
			item, err := store.SaveFile("same.jpg", "image/jpeg", bytes.NewBufferString(payload))
			if err != nil {
				errs <- err
				return
			}
			items <- item
		}(i)
	}

	wg.Wait()
	close(errs)
	close(items)

	for err := range errs {
		t.Fatalf("concurrent SaveFile failed: %v", err)
	}

	seen := make(map[string]bool)
	for item := range items {
		if filepath.Dir(item.Path) != expectedDayDir {
			t.Fatalf("item.Path dir = %q, want %q", filepath.Dir(item.Path), expectedDayDir)
		}
		if seen[item.Name] {
			t.Fatalf("duplicate filename generated concurrently: %q", item.Name)
		}
		seen[item.Name] = true
	}
	if len(seen) != count {
		t.Fatalf("got %d unique files, want %d", len(seen), count)
	}
}

func TestSaveNote(t *testing.T) {
	dir := testTempDir(t)
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	store.now = func() time.Time {
		return time.Date(2026, 12, 7, 14, 15, 16, 0, time.UTC)
	}

	if _, err := store.SaveNote("   \n\t  "); err == nil {
		t.Fatal("expected error for whitespace-only note")
	}

	item, err := store.SaveNote("  Hello from phone\nLine two  ")
	if err != nil {
		t.Fatalf("SaveNote: %v", err)
	}
	if item.Kind != KindNote {
		t.Fatalf("Kind = %q, want %q", item.Kind, KindNote)
	}
	if item.Name != "note-20261207-141516.txt" {
		t.Fatalf("Name = %q, want note-20261207-141516.txt", item.Name)
	}
	expectedDayDir := filepath.Join(dir, "2026-12 Dec", "07 Mon")
	if item.Path != filepath.Join(expectedDayDir, "note-20261207-141516.txt") {
		t.Fatalf("Path = %q, want %q", item.Path, filepath.Join(expectedDayDir, "note-20261207-141516.txt"))
	}

	content, err := os.ReadFile(item.Path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(content) != "Hello from phone\nLine two\n" {
		t.Fatalf("note content = %q", string(content))
	}

	secondNote, err := store.SaveNote("Second note same second")
	if err != nil {
		t.Fatalf("second SaveNote: %v", err)
	}
	if secondNote.Name != "note-20261207-141516 (2).txt" {
		t.Fatalf("secondNote.Name = %q, want note-20261207-141516 (2).txt", secondNote.Name)
	}
	if secondNote.Path != filepath.Join(expectedDayDir, "note-20261207-141516 (2).txt") {
		t.Fatalf("secondNote.Path = %q, want %q", secondNote.Path, filepath.Join(expectedDayDir, "note-20261207-141516 (2).txt"))
	}
}

func TestDuplicateNumericSuffixIncrementsCleanly(t *testing.T) {
	dir := testTempDir(t)
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	first, err := store.SaveFile("photo (2).jpg", "image/jpeg", bytes.NewBufferString("one"))
	if err != nil {
		t.Fatalf("first SaveFile: %v", err)
	}
	if first.Name != "photo (2).jpg" {
		t.Fatalf("first Name = %q, want photo (2).jpg", first.Name)
	}

	second, err := store.SaveFile("photo (2).jpg", "image/jpeg", bytes.NewBufferString("two"))
	if err != nil {
		t.Fatalf("second SaveFile: %v", err)
	}
	if second.Name != "photo (3).jpg" {
		t.Fatalf("second Name = %q, want photo (3).jpg", second.Name)
	}

	nonNumeric, err := store.SaveFile("photo (draft).jpg", "image/jpeg", bytes.NewBufferString("a"))
	if err != nil {
		t.Fatalf("nonNumeric first SaveFile: %v", err)
	}
	nonNumericDup, err := store.SaveFile("photo (draft).jpg", "image/jpeg", bytes.NewBufferString("b"))
	if err != nil {
		t.Fatalf("nonNumeric second SaveFile: %v", err)
	}
	if nonNumeric.Name != "photo (draft).jpg" || nonNumericDup.Name != "photo (draft) (2).jpg" {
		t.Fatalf("unexpected nonNumeric names: %q, %q", nonNumeric.Name, nonNumericDup.Name)
	}
}

func TestSaveFileDesktopINIDoesNotCollide(t *testing.T) {
	dir := testTempDir(t)
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	fixedTime := time.Date(2026, 12, 7, 14, 5, 9, 0, time.UTC)
	store.now = func() time.Time { return fixedTime }

	item, err := store.SaveFile("desktop.ini", "text/plain", bytes.NewBufferString("[.ShellClassInfo]\r\nIconResource=\\\\evil\\share\\x.ico\r\n"))
	if err != nil {
		t.Fatalf("SaveFile(desktop.ini): %v", err)
	}
	if item.Name != "_desktop.ini" {
		t.Fatalf("item.Name = %q, want _desktop.ini", item.Name)
	}
	expectedDayDir := filepath.Join(dir, "2026-12 Dec", "07 Mon")
	if item.Path != filepath.Join(expectedDayDir, "_desktop.ini") {
		t.Fatalf("item.Path = %q, want %q", item.Path, filepath.Join(expectedDayDir, "_desktop.ini"))
	}
	iniData, err := os.ReadFile(filepath.Join(expectedDayDir, "desktop.ini"))
	if err == nil && strings.Contains(string(iniData), "evil") {
		t.Fatalf("uploaded file overwrote folder desktop.ini: %q", string(iniData))
	}
}

func TestSaveNonImageFiles(t *testing.T) {
	dir := testTempDir(t)
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	fixed := time.Date(2026, 12, 12, 9, 8, 7, 0, time.UTC)
	store.now = func() time.Time { return fixed }
	expectedDayDir := filepath.Join(dir, "2026-12 Dec", "12 Sat")

	pdf1, err := store.SaveFile("report.pdf", "application/pdf", bytes.NewBufferString("%PDF-1.7"))
	if err != nil {
		t.Fatalf("SaveFile(report.pdf): %v", err)
	}
	if pdf1.Name != "report.pdf" || pdf1.Path != filepath.Join(expectedDayDir, "report.pdf") {
		t.Fatalf("pdf1 = (%q, %q)", pdf1.Name, pdf1.Path)
	}

	pdf2, err := store.SaveFile("report.pdf", "application/pdf", bytes.NewBufferString("%PDF-1.7-v2"))
	if err != nil {
		t.Fatalf("SaveFile(report.pdf dup): %v", err)
	}
	if pdf2.Name != "report (2).pdf" {
		t.Fatalf("pdf2.Name = %q, want report (2).pdf", pdf2.Name)
	}

	zipItem, err := store.SaveFile("bundle.zip", "application/zip", bytes.NewBufferString("PK\x03\x04"))
	if err != nil {
		t.Fatalf("SaveFile(bundle.zip): %v", err)
	}
	if zipItem.Name != "bundle.zip" {
		t.Fatalf("zipItem.Name = %q, want bundle.zip", zipItem.Name)
	}

	mp4Item, err := store.SaveFile("clip.mp4", "video/mp4", bytes.NewBufferString("mp4-data"))
	if err != nil {
		t.Fatalf("SaveFile(clip.mp4): %v", err)
	}
	if mp4Item.Name != "clip.mp4" {
		t.Fatalf("mp4Item.Name = %q, want clip.mp4", mp4Item.Name)
	}

	unnamedPDF, err := store.SaveFile("", "application/pdf", bytes.NewBufferString("%PDF-anon"))
	if err != nil {
		t.Fatalf("SaveFile(unnamed pdf): %v", err)
	}
	if unnamedPDF.Name != "file-20261212-090807.pdf" {
		t.Fatalf("unnamedPDF.Name = %q, want file-20261212-090807.pdf", unnamedPDF.Name)
	}

	unnamedBin, err := store.SaveFile("", "application/octet-stream", bytes.NewBufferString("raw-bytes"))
	if err != nil {
		t.Fatalf("SaveFile(unnamed bin): %v", err)
	}
	if unnamedBin.Name != "file-20261212-090807" {
		t.Fatalf("unnamedBin.Name = %q, want file-20261212-090807", unnamedBin.Name)
	}
}
