package storage

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"../../secret/photo.jpg", "photo.jpg"},
		{`C:\Users\phone\DCIM\IMG_001.PNG`, "IMG_001.PNG"},
		{`bad<name>:file?.jpg`, "bad_name__file_.jpg"},
		{"CON.jpg", "_CON.jpg"},
		{"nul", "_nul"},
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
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	fixedTime := time.Date(2026, 12, 7, 14, 5, 9, 0, time.UTC)
	store.now = func() time.Time { return fixedTime }

	first, err := store.SaveFile("photo.jpg", "image/jpeg", bytes.NewBufferString("one"))
	if err != nil {
		t.Fatalf("first SaveFile: %v", err)
	}
	if first.Name != "photo.jpg" {
		t.Fatalf("first Name = %q, want photo.jpg", first.Name)
	}

	second, err := store.SaveFile("photo.jpg", "image/jpeg", bytes.NewBufferString("two"))
	if err != nil {
		t.Fatalf("second SaveFile: %v", err)
	}
	if second.Name != "photo (2).jpg" {
		t.Fatalf("second Name = %q, want photo (2).jpg", second.Name)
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
}

func TestSaveFileConcurrent(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	const count = 20
	var wg sync.WaitGroup
	errs := make(chan error, count)
	names := make(chan string, count)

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
			names <- item.Name
		}(i)
	}

	wg.Wait()
	close(errs)
	close(names)

	for err := range errs {
		t.Fatalf("concurrent SaveFile failed: %v", err)
	}

	seen := make(map[string]bool)
	for name := range names {
		if seen[name] {
			t.Fatalf("duplicate filename generated concurrently: %q", name)
		}
		seen[name] = true
	}
	if len(seen) != count {
		t.Fatalf("got %d unique files, want %d", len(seen), count)
	}
}

func TestSaveNote(t *testing.T) {
	dir := t.TempDir()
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

	content, err := os.ReadFile(filepath.Join(dir, item.Name))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(content) != "Hello from phone\nLine two\n" {
		t.Fatalf("note content = %q", string(content))
	}
}
