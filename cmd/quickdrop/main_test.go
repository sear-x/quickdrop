package main

import (
	"context"
	"sync"
	"testing"

	"github.com/sear-x/quickdrop/internal/storage"
)

type noopCopier struct{}

func (noopCopier) CopyText(string) error      { return nil }
func (noopCopier) CopyImageFile(string) error { return nil }
func (noopCopier) CopyFile(string) error      { return nil }

func TestStartAutoCopyWorkerConcurrentEnqueueAndStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	enqueue, stop := startAutoCopyWorker(ctx, noopCopier{}, false)

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				enqueue(storage.SavedItem{ID: "x", Kind: storage.KindNote, Name: "n.txt"})
			}
		}()
	}

	stop()
	stop()
	wg.Wait()

	// Enqueueing after stop must be a safe no-op and never panic.
	enqueue(storage.SavedItem{ID: "after", Kind: storage.KindNote, Name: "n.txt"})
}

func TestValidateHostOverrideAndFormatPhoneURL(t *testing.T) {
	valid := []struct {
		raw  string
		want string
	}{
		{"192.168.1.42", "192.168.1.42"},
		{"  10.0.0.5  ", "10.0.0.5"},
		{"::1", "::1"},
		{"[::1]", "::1"},
		{"my-pc.local", "my-pc.local"},
	}
	for _, tc := range valid {
		got, err := validateHostOverride(tc.raw)
		if err != nil {
			t.Errorf("validateHostOverride(%q) unexpected error: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("validateHostOverride(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"http://192.168.1.5",
		"192.168.1.5:8787",
		"192.168.1.5/path",
		"my host",
		"host?x=1",
		"-badhost",
		"bad..host",
	}
	for _, raw := range invalid {
		if got, err := validateHostOverride(raw); err == nil {
			t.Errorf("validateHostOverride(%q) = %q, want error", raw, got)
		}
	}

	if got := formatPhoneURL("192.168.1.42", 8787, "tok"); got != "http://192.168.1.42:8787/s/tok/" {
		t.Errorf("formatPhoneURL IPv4 = %q", got)
	}
	if got := formatPhoneURL("::1", 8787, "tok"); got != "http://[::1]:8787/s/tok/" {
		t.Errorf("formatPhoneURL IPv6 = %q", got)
	}
}
