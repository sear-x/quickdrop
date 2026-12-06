package desktop_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sear-x/quickdrop/internal/clipboard"
	"github.com/sear-x/quickdrop/internal/desktop"
	"github.com/sear-x/quickdrop/internal/storage"
	"github.com/sear-x/quickdrop/web"
)

const testUIToken = "ui-token-secret-456"

type mockCopier struct {
	mu          sync.Mutex
	copiedTexts []string
	copiedPaths []string
	imageErr    error
	textErr     error
}

func (m *mockCopier) CopyText(text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.textErr != nil {
		return m.textErr
	}
	m.copiedTexts = append(m.copiedTexts, text)
	return nil
}

func (m *mockCopier) CopyImageFile(path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.imageErr != nil {
		return m.imageErr
	}
	m.copiedPaths = append(m.copiedPaths, path)
	return nil
}

type mockOpener struct {
	mu           sync.Mutex
	openedDirs   []string
	revealedArgs [][2]string
}

func (m *mockOpener) OpenFolder(dir string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.openedDirs = append(m.openedDirs, dir)
	return nil
}

func (m *mockOpener) RevealFile(path, fallbackDir string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.revealedArgs = append(m.revealedArgs, [2]string{path, fallbackDir})
	return nil
}

func newTestDesktopHandler(t *testing.T, ctx context.Context) (http.Handler, *desktop.Hub, *mockCopier, *mockOpener, string) {
	t.Helper()
	dir := t.TempDir()
	hub := desktop.NewHub()
	copier := &mockCopier{}
	opener := &mockOpener{}

	h := desktop.NewHandler(desktop.Config{
		UIToken:     testUIToken,
		PhoneURL:    "http://192.168.1.50:8787/s/phone-tok/",
		DropDir:     dir,
		QRSVG:       "<svg></svg>",
		Assets:      web.Assets,
		Hub:         hub,
		Copier:      copier,
		Opener:      opener,
		ShutdownCtx: ctx,
	})
	return h, hub, copier, opener, dir
}

func TestTokenGatingAndHeaders(t *testing.T) {
	h, hub, _, _, _ := newTestDesktopHandler(t, context.Background())
	defer hub.Close()

	for _, path := range []string{"/", "/state", "/ui/", "/ui/wrong/state", "/ui/" + testUIToken + "/nope"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s returned %d, want 404", path, rec.Code)
		}
	}

	// POST without X-QuickDrop-UI header is rejected.
	req := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/open-folder", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("POST open-folder without UI header returned %d, want 403", rec.Code)
	}
}

func TestStateAndCopyAndOpenFolderActions(t *testing.T) {
	h, hub, copier, opener, dir := newTestDesktopHandler(t, context.Background())
	defer hub.Close()

	store, err := storage.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Save a note longer than the 120-rune preview so we verify full text is copied.
	longNote := strings.Repeat("Hello QuickDrop! ", 15) + "\nSecond line"
	noteItem, err := store.SaveNote(longNote)
	if err != nil {
		t.Fatal(err)
	}
	photoItem, err := store.SaveFile("pic.png", "image/png", strings.NewReader("fake-png"))
	if err != nil {
		t.Fatal(err)
	}

	hub.Add(noteItem)
	hub.Add(photoItem)

	// Verify /state returns newest first.
	reqState := httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/state", nil)
	recState := httptest.NewRecorder()
	h.ServeHTTP(recState, reqState)
	if recState.Code != http.StatusOK {
		t.Fatalf("GET state returned %d", recState.Code)
	}
	var st struct {
		PhoneURL string              `json:"phoneURL"`
		DropDir  string              `json:"dropDir"`
		QRSVG    string              `json:"qrSvg"`
		Items    []storage.SavedItem `json:"items"`
	}
	if err := json.Unmarshal(recState.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Items) != 2 || st.Items[0].ID != photoItem.ID || st.Items[1].ID != noteItem.ID {
		t.Fatalf("unexpected state items order: %+v", st.Items)
	}

	// Copy note -> must copy full file content.
	reqCopyNote := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/items/"+noteItem.ID+"/copy", nil)
	reqCopyNote.Header.Set("X-QuickDrop-UI", "1")
	recCopyNote := httptest.NewRecorder()
	h.ServeHTTP(recCopyNote, reqCopyNote)
	if recCopyNote.Code != http.StatusOK {
		t.Fatalf("copy note returned %d: %s", recCopyNote.Code, recCopyNote.Body.String())
	}
	if len(copier.copiedTexts) != 1 || copier.copiedTexts[0] != strings.TrimSpace(longNote) {
		t.Fatalf("copied note mismatch: %+v", copier.copiedTexts)
	}

	// Copy photo -> passes authoritative file path.
	reqCopyPhoto := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/items/"+photoItem.ID+"/copy", nil)
	reqCopyPhoto.Header.Set("X-QuickDrop-UI", "1")
	recCopyPhoto := httptest.NewRecorder()
	h.ServeHTTP(recCopyPhoto, reqCopyPhoto)
	if recCopyPhoto.Code != http.StatusOK {
		t.Fatalf("copy photo returned %d: %s", recCopyPhoto.Code, recCopyPhoto.Body.String())
	}
	if len(copier.copiedPaths) != 1 || copier.copiedPaths[0] != photoItem.Path {
		t.Fatalf("copied paths = %+v, want [%s]", copier.copiedPaths, photoItem.Path)
	}

	// Unsupported image format returns 422 with clear error message.
	copier.mu.Lock()
	copier.imageErr = errors.Join(clipboard.ErrUnsupportedImageFormat, errors.New("heic"))
	copier.mu.Unlock()
	recUnsupported := httptest.NewRecorder()
	h.ServeHTTP(recUnsupported, reqCopyPhoto)
	if recUnsupported.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unsupported image copy returned %d, want 422", recUnsupported.Code)
	}

	// Reveal item in Explorer & Open Folder.
	reqReveal := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/items/"+photoItem.ID+"/open-folder", nil)
	reqReveal.Header.Set("X-QuickDrop-UI", "1")
	recReveal := httptest.NewRecorder()
	h.ServeHTTP(recReveal, reqReveal)
	if recReveal.Code != http.StatusOK {
		t.Fatalf("reveal returned %d", recReveal.Code)
	}
	if len(opener.revealedArgs) != 1 || opener.revealedArgs[0] != [2]string{photoItem.Path, dir} {
		t.Fatalf("revealedArgs = %+v", opener.revealedArgs)
	}

	reqOpen := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/open-folder", nil)
	reqOpen.Header.Set("X-QuickDrop-UI", "1")
	recOpen := httptest.NewRecorder()
	h.ServeHTTP(recOpen, reqOpen)
	if recOpen.Code != http.StatusOK {
		t.Fatalf("open-folder returned %d", recOpen.Code)
	}
	if len(opener.openedDirs) != 1 || opener.openedDirs[0] != dir {
		t.Fatalf("openedDirs = %+v", opener.openedDirs)
	}

	// Thumbnail GET returns file bytes.
	reqFile := httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/items/"+photoItem.ID+"/file", nil)
	recFile := httptest.NewRecorder()
	h.ServeHTTP(recFile, reqFile)
	if recFile.Code != http.StatusOK || recFile.Body.String() != "fake-png" {
		t.Fatalf("GET item file returned %d body=%q", recFile.Code, recFile.Body.String())
	}

	// Unknown item ID returns 404.
	reqMissing := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/items/nonexistent/copy", nil)
	reqMissing.Header.Set("X-QuickDrop-UI", "1")
	recMissing := httptest.NewRecorder()
	h.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("missing item copy returned %d, want 404", recMissing.Code)
	}
}

type sseResponseWriter struct {
	header      http.Header
	pw          *io.PipeWriter
	statusOnce  sync.Once
	statusCh    chan int
	flushedOnce sync.Once
	flushedCh   chan struct{}
}

func newSSEResponseWriter() (*sseResponseWriter, *io.PipeReader) {
	pr, pw := io.Pipe()
	return &sseResponseWriter{
		header:    make(http.Header),
		pw:        pw,
		statusCh:  make(chan int, 1),
		flushedCh: make(chan struct{}),
	}, pr
}

func (w *sseResponseWriter) Header() http.Header {
	return w.header
}

func (w *sseResponseWriter) WriteHeader(code int) {
	w.statusOnce.Do(func() {
		w.statusCh <- code
	})
}

func (w *sseResponseWriter) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.pw.Write(p)
}

func (w *sseResponseWriter) Flush() {
	w.flushedOnce.Do(func() {
		close(w.flushedCh)
	})
}

func TestLiveSSEEventsAndCleanClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	h, hub, _, _, dir := newTestDesktopHandler(t, ctx)

	rw, pr := newSSEResponseWriter()
	defer pr.Close()

	req := httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/events", nil).WithContext(ctx)
	handlerDone := make(chan struct{})
	go func() {
		defer close(handlerDone)
		defer rw.pw.Close()
		h.ServeHTTP(rw, req)
	}()

	select {
	case code := <-rw.statusCh:
		if code != http.StatusOK {
			t.Fatalf("events status = %d", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SSE status")
	}

	lineCh := make(chan string, 16)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		scanner := bufio.NewScanner(pr)
		for scanner.Scan() {
			lineCh <- scanner.Text()
		}
	}()

	// Wait for initial ": ok" heartbeat before emitting an item.
	select {
	case line := <-lineCh:
		if line != ": ok" {
			t.Fatalf("expected initial ': ok', got %q", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SSE handshake")
	}

	item := storage.SavedItem{
		ID:      "evt-1",
		Kind:    storage.KindFile,
		Name:    "img.jpg",
		Path:    filepath.Join(dir, "img.jpg"),
		Size:    42,
		SavedAt: time.Now(),
	}
	_ = os.WriteFile(item.Path, []byte("x"), 0o644)
	hub.Add(item)

	var gotData string
	deadline := time.After(2 * time.Second)
	for gotData == "" {
		select {
		case line := <-lineCh:
			if strings.HasPrefix(line, "data: ") {
				gotData = strings.TrimPrefix(line, "data: ")
			}
		case <-deadline:
			t.Fatal("timed out waiting for SSE item event")
		}
	}

	var decoded storage.SavedItem
	if err := json.Unmarshal([]byte(gotData), &decoded); err != nil {
		t.Fatalf("unmarshal SSE payload: %v", err)
	}
	if decoded.ID != "evt-1" {
		t.Fatalf("SSE item ID = %q, want evt-1", decoded.ID)
	}

	// Closing the hub must immediately unblock and end the SSE stream.
	hub.Close()
	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("SSE handler did not exit promptly after Hub.Close()")
	}
	select {
	case <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("SSE stream reader did not close promptly after Hub.Close()")
	}
}
