package desktop_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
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
	copiedFiles []string
	imageErr    error
	fileErr     error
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

func (m *mockCopier) CopyFile(path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fileErr != nil {
		return m.fileErr
	}
	m.copiedFiles = append(m.copiedFiles, path)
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

func newTestDesktopHandler(t *testing.T, ctx context.Context) (http.Handler, *desktop.Hub, *mockCopier, *mockOpener, string) {
	t.Helper()
	dir := testTempDir(t)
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
		AutoCopy:    true,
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
		AutoCopy bool                `json:"autoCopy"`
		Items    []storage.SavedItem `json:"items"`
	}
	if err := json.Unmarshal(recState.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if !st.AutoCopy {
		t.Fatalf("expected AutoCopy=true in /state")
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

	// Unsupported image or non-image format falls back to CopyFile (CF_HDROP) -> 200.
	copier.mu.Lock()
	copier.imageErr = errors.Join(clipboard.ErrUnsupportedImageFormat, errors.New("heic"))
	copier.mu.Unlock()
	recFallback := httptest.NewRecorder()
	h.ServeHTTP(recFallback, reqCopyPhoto)
	if recFallback.Code != http.StatusOK {
		t.Fatalf("file copy fallback returned %d: %s", recFallback.Code, recFallback.Body.String())
	}
	if len(copier.copiedFiles) != 1 || copier.copiedFiles[0] != photoItem.Path {
		t.Fatalf("copiedFiles = %+v, want [%s]", copier.copiedFiles, photoItem.Path)
	}

	// CopyFile missing file returns 404; generic error returns 500.
	copier.mu.Lock()
	copier.fileErr = os.ErrNotExist
	copier.mu.Unlock()
	recCopyMissing := httptest.NewRecorder()
	h.ServeHTTP(recCopyMissing, reqCopyPhoto)
	if recCopyMissing.Code != http.StatusNotFound {
		t.Fatalf("missing file copy returned %d, want 404", recCopyMissing.Code)
	}

	copier.mu.Lock()
	copier.fileErr = errors.New("clipboard busy")
	copier.mu.Unlock()
	recCopyErr := httptest.NewRecorder()
	h.ServeHTTP(recCopyErr, reqCopyPhoto)
	if recCopyErr.Code != http.StatusInternalServerError {
		t.Fatalf("failing file copy returned %d, want 500", recCopyErr.Code)
	}
	copier.mu.Lock()
	copier.imageErr = nil
	copier.fileErr = nil
	copier.mu.Unlock()

	// Reveal item in Explorer & Open Folder.
	reqReveal := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/items/"+photoItem.ID+"/open-folder", nil)
	reqReveal.Header.Set("X-QuickDrop-UI", "1")
	recReveal := httptest.NewRecorder()
	h.ServeHTTP(recReveal, reqReveal)
	if recReveal.Code != http.StatusOK {
		t.Fatalf("reveal returned %d", recReveal.Code)
	}
	photoDayDir := filepath.Dir(photoItem.Path)
	if len(opener.revealedArgs) != 1 || opener.revealedArgs[0] != [2]string{photoItem.Path, photoDayDir} {
		t.Fatalf("revealedArgs = %+v, want [%s %s]", opener.revealedArgs, photoItem.Path, photoDayDir)
	}

	reqOpen := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/open-folder", nil)
	reqOpen.Header.Set("X-QuickDrop-UI", "1")
	recOpen := httptest.NewRecorder()
	h.ServeHTTP(recOpen, reqOpen)
	if recOpen.Code != http.StatusOK {
		t.Fatalf("open-folder returned %d", recOpen.Code)
	}
	if len(opener.openedDirs) != 1 || opener.openedDirs[0] != dir {
		t.Fatalf("openedDirs = %+v, want [%s]", opener.openedDirs, dir)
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

func TestOpenFolderAlwaysTargetsRootDropDir(t *testing.T) {
	h, hub, _, opener, dir := newTestDesktopHandler(t, context.Background())
	defer hub.Close()

	postOpen := func() {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/open-folder", nil)
		req.Header.Set("X-QuickDrop-UI", "1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("open-folder returned %d: %s", rec.Code, rec.Body.String())
		}
	}

	postReveal := func(id string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/items/"+id+"/open-folder", nil)
		req.Header.Set("X-QuickDrop-UI", "1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("reveal returned %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 1. Empty session opens root drop dir.
	postOpen()
	if len(opener.openedDirs) != 1 || opener.openedDirs[0] != dir {
		t.Fatalf("empty session openedDirs = %+v, want [%s]", opener.openedDirs, dir)
	}

	// 2. Receiving an item in a dated subfolder still opens root drop dir for top Open Folder.
	day1Dir := filepath.Join(dir, "2026-12 Dec", "07 Mon")
	if err := os.MkdirAll(day1Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	day1Path := filepath.Join(day1Dir, "a.jpg")
	if err := os.WriteFile(day1Path, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	hub.Add(storage.SavedItem{ID: "day-1", Kind: storage.KindFile, Name: "a.jpg", Path: day1Path})

	postOpen()
	if len(opener.openedDirs) != 2 || opener.openedDirs[1] != dir {
		t.Fatalf("day1 openedDirs = %+v, want [%s]", opener.openedDirs, dir)
	}

	// 3. Receiving a newer item on another day still opens root drop dir.
	day2Dir := filepath.Join(dir, "2026-12 Dec", "08 Tue")
	if err := os.MkdirAll(day2Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	day2Path := filepath.Join(day2Dir, "b.jpg")
	if err := os.WriteFile(day2Path, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	hub.Add(storage.SavedItem{ID: "day-2", Kind: storage.KindFile, Name: "b.jpg", Path: day2Path})

	postOpen()
	if len(opener.openedDirs) != 3 || opener.openedDirs[2] != dir {
		t.Fatalf("day2 openedDirs = %+v, want [%s]", opener.openedDirs, dir)
	}

	// 4. Per-row reveal continues to reveal the item in its day folder and falls back to root if deleted.
	postReveal("day-2")
	if len(opener.revealedArgs) != 1 || opener.revealedArgs[0] != [2]string{day2Path, day2Dir} {
		t.Fatalf("revealedArgs = %+v, want [%s %s]", opener.revealedArgs, day2Path, day2Dir)
	}
	if err := os.RemoveAll(day2Dir); err != nil {
		t.Fatal(err)
	}
	postReveal("day-2")
	if len(opener.revealedArgs) != 2 || opener.revealedArgs[1] != [2]string{day2Path, dir} {
		t.Fatalf("deleted day2 fallback revealedArgs = %+v, want [%s %s]", opener.revealedArgs, day2Path, dir)
	}
}

func TestCopyURLEndpoint(t *testing.T) {
	dir := testTempDir(t)
	hub := desktop.NewHub()
	defer hub.Close()
	copier := &mockCopier{}

	initialURL := "http://192.168.1.50:8787/s/initial-tok-123/"
	rotatedURL := "http://192.168.1.50:8787/s/rotated-tok-789/"

	h := desktop.NewHandler(desktop.Config{
		UIToken:  testUIToken,
		PhoneURL: initialURL,
		DropDir:  dir,
		QRSVG:    "<svg></svg>",
		Assets:   web.Assets,
		Hub:      hub,
		Copier:   copier,
		OnResetQR: func() (desktop.PairInfo, error) {
			return desktop.PairInfo{
				PhoneURL: rotatedURL,
				QRSVG:    "<svg><rect/></svg>",
			}, nil
		},
	})

	// 1. Wrong method -> 405.
	recMethod := httptest.NewRecorder()
	h.ServeHTTP(recMethod, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/copy-url", nil))
	if recMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET copy-url returned %d, want 405", recMethod.Code)
	}

	// 2. Missing UI header -> 403.
	recNoHdr := httptest.NewRecorder()
	h.ServeHTTP(recNoHdr, httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/copy-url", nil))
	if recNoHdr.Code != http.StatusForbidden {
		t.Fatalf("POST copy-url without header returned %d, want 403", recNoHdr.Code)
	}

	// 3. Wrong UI token -> 404.
	reqBadTok := httptest.NewRequest(http.MethodPost, "/ui/wrong/copy-url", nil)
	reqBadTok.Header.Set("X-QuickDrop-UI", "1")
	recBadTok := httptest.NewRecorder()
	h.ServeHTTP(recBadTok, reqBadTok)
	if recBadTok.Code != http.StatusNotFound {
		t.Fatalf("POST copy-url with wrong token returned %d, want 404", recBadTok.Code)
	}

	// 4. Copies initial PhoneURL.
	reqCopy1 := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/copy-url", nil)
	reqCopy1.Header.Set("X-QuickDrop-UI", "1")
	recCopy1 := httptest.NewRecorder()
	h.ServeHTTP(recCopy1, reqCopy1)
	if recCopy1.Code != http.StatusOK {
		t.Fatalf("POST copy-url returned %d: %s", recCopy1.Code, recCopy1.Body.String())
	}
	if len(copier.copiedTexts) != 1 || copier.copiedTexts[0] != initialURL {
		t.Fatalf("copiedTexts = %+v, want [%q]", copier.copiedTexts, initialURL)
	}

	// 5. After reset-qr, copies rotated PhoneURL.
	reqReset := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/reset-qr", nil)
	reqReset.Header.Set("X-QuickDrop-UI", "1")
	recReset := httptest.NewRecorder()
	h.ServeHTTP(recReset, reqReset)
	if recReset.Code != http.StatusOK {
		t.Fatalf("POST reset-qr returned %d: %s", recReset.Code, recReset.Body.String())
	}

	reqCopy2 := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/copy-url", nil)
	reqCopy2.Header.Set("X-QuickDrop-UI", "1")
	recCopy2 := httptest.NewRecorder()
	h.ServeHTTP(recCopy2, reqCopy2)
	if recCopy2.Code != http.StatusOK {
		t.Fatalf("POST copy-url after reset returned %d: %s", recCopy2.Code, recCopy2.Body.String())
	}
	if len(copier.copiedTexts) != 2 || copier.copiedTexts[1] != rotatedURL {
		t.Fatalf("copiedTexts after reset = %+v, want second [%q]", copier.copiedTexts, rotatedURL)
	}
}

func TestCopyItemHelper(t *testing.T) {
	dir := testTempDir(t)
	store, err := storage.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	noteItem, err := store.SaveNote("Quick note line")
	if err != nil {
		t.Fatal(err)
	}
	photoItem, err := store.SaveFile("pic.jpg", "image/jpeg", strings.NewReader("jpeg-data"))
	if err != nil {
		t.Fatal(err)
	}

	copier := &mockCopier{}

	msg, err := desktop.CopyItem(noteItem, copier)
	if err != nil || msg != "Copied note to clipboard" {
		t.Fatalf("CopyItem note = (%q, %v)", msg, err)
	}
	if len(copier.copiedTexts) != 1 || copier.copiedTexts[0] != "Quick note line" {
		t.Fatalf("copiedTexts = %+v", copier.copiedTexts)
	}

	msg, err = desktop.CopyItem(photoItem, copier)
	if err != nil || msg != "Copied photo to clipboard" {
		t.Fatalf("CopyItem photo = (%q, %v)", msg, err)
	}
	if len(copier.copiedPaths) != 1 || copier.copiedPaths[0] != photoItem.Path {
		t.Fatalf("copiedPaths = %+v", copier.copiedPaths)
	}

	copier.imageErr = clipboard.ErrUnsupportedImageFormat
	msg, err = desktop.CopyItem(photoItem, copier)
	if err != nil || msg != "Copied file to clipboard" {
		t.Fatalf("CopyItem non-image fallback = (%q, %v)", msg, err)
	}
	if len(copier.copiedFiles) != 1 || copier.copiedFiles[0] != photoItem.Path {
		t.Fatalf("copiedFiles = %+v, want [%s]", copier.copiedFiles, photoItem.Path)
	}

	copier.fileErr = errors.New("clipboard busy")
	if _, err := desktop.CopyItem(photoItem, copier); err == nil {
		t.Fatalf("expected CopyFile error, got nil")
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

func TestResetQREndpoint(t *testing.T) {
	dir := testTempDir(t)
	hub := desktop.NewHub()
	defer hub.Close()

	var resetErr error
	nextInfo := desktop.PairInfo{
		PhoneURL: "http://192.168.1.50:8787/s/rotated-tok-789/",
		QRSVG:    "<svg><rect id=\"new\"/></svg>",
	}

	h := desktop.NewHandler(desktop.Config{
		UIToken:  testUIToken,
		PhoneURL: "http://192.168.1.50:8787/s/initial-tok-123/",
		DropDir:  dir,
		QRSVG:    "<svg><rect id=\"old\"/></svg>",
		Assets:   web.Assets,
		Hub:      hub,
		OnResetQR: func() (desktop.PairInfo, error) {
			if resetErr != nil {
				return desktop.PairInfo{}, resetErr
			}
			return nextInfo, nil
		},
	})

	// 1. Wrong method -> 405.
	recMethod := httptest.NewRecorder()
	h.ServeHTTP(recMethod, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/reset-qr", nil))
	if recMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET reset-qr returned %d, want 405", recMethod.Code)
	}

	// 2. Missing UI header -> 403.
	recNoHdr := httptest.NewRecorder()
	h.ServeHTTP(recNoHdr, httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/reset-qr", nil))
	if recNoHdr.Code != http.StatusForbidden {
		t.Fatalf("POST reset-qr without header returned %d, want 403", recNoHdr.Code)
	}

	// 3. Wrong UI token -> 404.
	reqBadTok := httptest.NewRequest(http.MethodPost, "/ui/wrong/reset-qr", nil)
	reqBadTok.Header.Set("X-QuickDrop-UI", "1")
	recBadTok := httptest.NewRecorder()
	h.ServeHTTP(recBadTok, reqBadTok)
	if recBadTok.Code != http.StatusNotFound {
		t.Fatalf("POST reset-qr with wrong token returned %d, want 404", recBadTok.Code)
	}

	// 4. Error from OnResetQR -> 500, previous /state intact.
	resetErr = errors.New("disk full")
	reqFail := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/reset-qr", nil)
	reqFail.Header.Set("X-QuickDrop-UI", "1")
	recFail := httptest.NewRecorder()
	h.ServeHTTP(recFail, reqFail)
	if recFail.Code != http.StatusInternalServerError {
		t.Fatalf("POST reset-qr failure returned %d, want 500", recFail.Code)
	}

	recStateBefore := httptest.NewRecorder()
	h.ServeHTTP(recStateBefore, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/state", nil))
	var stateBefore struct {
		PhoneURL string `json:"phoneURL"`
		QRSVG    string `json:"qrSvg"`
	}
	if err := json.Unmarshal(recStateBefore.Body.Bytes(), &stateBefore); err != nil {
		t.Fatal(err)
	}
	if stateBefore.PhoneURL != "http://192.168.1.50:8787/s/initial-tok-123/" {
		t.Fatalf("PhoneURL changed on failed reset: %q", stateBefore.PhoneURL)
	}

	// 5. Success -> 200 with updated PairInfo and /state reflects new values.
	resetErr = nil
	reqOK := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/reset-qr", nil)
	reqOK.Header.Set("X-QuickDrop-UI", "1")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("POST reset-qr returned %d: %s", recOK.Code, recOK.Body.String())
	}

	var resetResp struct {
		OK       bool   `json:"ok"`
		Message  string `json:"message"`
		PhoneURL string `json:"phoneURL"`
		QRSVG    string `json:"qrSvg"`
	}
	if err := json.Unmarshal(recOK.Body.Bytes(), &resetResp); err != nil {
		t.Fatal(err)
	}
	if !resetResp.OK || resetResp.PhoneURL != nextInfo.PhoneURL || resetResp.QRSVG != nextInfo.QRSVG {
		t.Fatalf("unexpected reset response: %+v", resetResp)
	}

	recStateAfter := httptest.NewRecorder()
	h.ServeHTTP(recStateAfter, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/state", nil))
	var stateAfter struct {
		PhoneURL string `json:"phoneURL"`
		QRSVG    string `json:"qrSvg"`
	}
	if err := json.Unmarshal(recStateAfter.Body.Bytes(), &stateAfter); err != nil {
		t.Fatal(err)
	}
	if stateAfter.PhoneURL != nextInfo.PhoneURL || stateAfter.QRSVG != nextInfo.QRSVG {
		t.Fatalf("state after reset = %+v, want %+v", stateAfter, nextInfo)
	}
}

func TestDismissAndClearAreUIOnly(t *testing.T) {
	h, hub, _, _, dir := newTestDesktopHandler(t, context.Background())
	defer hub.Close()

	store, err := storage.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	noteItem, err := store.SaveNote("Keep this file on disk")
	if err != nil {
		t.Fatal(err)
	}
	photoItem, err := store.SaveFile("pic.png", "image/png", strings.NewReader("png-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	hub.Add(noteItem)
	hub.Add(photoItem)

	// Method, header, token, and missing-item checks on dismiss.
	recMethod := httptest.NewRecorder()
	h.ServeHTTP(recMethod, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/items/"+photoItem.ID+"/dismiss", nil))
	if recMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET dismiss returned %d, want 405", recMethod.Code)
	}

	recNoHdr := httptest.NewRecorder()
	h.ServeHTTP(recNoHdr, httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/items/"+photoItem.ID+"/dismiss", nil))
	if recNoHdr.Code != http.StatusForbidden {
		t.Fatalf("POST dismiss without UI header returned %d, want 403", recNoHdr.Code)
	}

	reqBadTok := httptest.NewRequest(http.MethodPost, "/ui/wrong/items/"+photoItem.ID+"/dismiss", nil)
	reqBadTok.Header.Set("X-QuickDrop-UI", "1")
	recBadTok := httptest.NewRecorder()
	h.ServeHTTP(recBadTok, reqBadTok)
	if recBadTok.Code != http.StatusNotFound {
		t.Fatalf("POST dismiss with wrong token returned %d, want 404", recBadTok.Code)
	}

	reqMissing := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/items/nonexistent/dismiss", nil)
	reqMissing.Header.Set("X-QuickDrop-UI", "1")
	recMissing := httptest.NewRecorder()
	h.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("POST dismiss missing item returned %d, want 404", recMissing.Code)
	}

	// Dismiss photo from UI list and confirm disk file remains intact.
	reqDismiss := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/items/"+photoItem.ID+"/dismiss", nil)
	reqDismiss.Header.Set("X-QuickDrop-UI", "1")
	recDismiss := httptest.NewRecorder()
	h.ServeHTTP(recDismiss, reqDismiss)
	if recDismiss.Code != http.StatusOK {
		t.Fatalf("POST dismiss returned %d: %s", recDismiss.Code, recDismiss.Body.String())
	}

	recStateAfterDismiss := httptest.NewRecorder()
	h.ServeHTTP(recStateAfterDismiss, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/state", nil))
	var state1 struct {
		Items []storage.SavedItem `json:"items"`
	}
	if err := json.Unmarshal(recStateAfterDismiss.Body.Bytes(), &state1); err != nil {
		t.Fatal(err)
	}
	if len(state1.Items) != 1 || state1.Items[0].ID != noteItem.ID {
		t.Fatalf("items after dismiss = %+v, want only [%s]", state1.Items, noteItem.ID)
	}
	if _, err := os.Stat(photoItem.Path); err != nil {
		t.Fatalf("expected dismissed photo to remain on disk: %v", err)
	}

	// Method, header, and token checks on clear.
	recClearGet := httptest.NewRecorder()
	h.ServeHTTP(recClearGet, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/clear", nil))
	if recClearGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET clear returned %d, want 405", recClearGet.Code)
	}

	recClearNoHdr := httptest.NewRecorder()
	h.ServeHTTP(recClearNoHdr, httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/clear", nil))
	if recClearNoHdr.Code != http.StatusForbidden {
		t.Fatalf("POST clear without UI header returned %d, want 403", recClearNoHdr.Code)
	}

	reqClearBadTok := httptest.NewRequest(http.MethodPost, "/ui/wrong/clear", nil)
	reqClearBadTok.Header.Set("X-QuickDrop-UI", "1")
	recClearBadTok := httptest.NewRecorder()
	h.ServeHTTP(recClearBadTok, reqClearBadTok)
	if recClearBadTok.Code != http.StatusNotFound {
		t.Fatalf("POST clear with wrong token returned %d, want 404", recClearBadTok.Code)
	}

	// Clear UI list and confirm both files remain intact on disk.
	reqClear := httptest.NewRequest(http.MethodPost, "/ui/"+testUIToken+"/clear", nil)
	reqClear.Header.Set("X-QuickDrop-UI", "1")
	recClear := httptest.NewRecorder()
	h.ServeHTTP(recClear, reqClear)
	if recClear.Code != http.StatusOK {
		t.Fatalf("POST clear returned %d: %s", recClear.Code, recClear.Body.String())
	}

	recStateAfterClear := httptest.NewRecorder()
	h.ServeHTTP(recStateAfterClear, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/state", nil))
	var state2 struct {
		Items []storage.SavedItem `json:"items"`
	}
	if err := json.Unmarshal(recStateAfterClear.Body.Bytes(), &state2); err != nil {
		t.Fatal(err)
	}
	if len(state2.Items) != 0 {
		t.Fatalf("items after clear = %+v, want empty", state2.Items)
	}
	if _, err := os.Stat(photoItem.Path); err != nil {
		t.Fatalf("expected cleared photo to remain on disk: %v", err)
	}
	if _, err := os.Stat(noteItem.Path); err != nil {
		t.Fatalf("expected cleared note to remain on disk: %v", err)
	}
}

func TestNoteFileEndpointServesFullMultilineText(t *testing.T) {
	h, hub, _, _, dir := newTestDesktopHandler(t, context.Background())
	defer hub.Close()

	store, err := storage.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	fullNote := strings.Repeat("Line one of a longer note. ", 10) + "\nLine two\nLine three"
	noteItem, err := store.SaveNote(fullNote)
	if err != nil {
		t.Fatal(err)
	}
	hub.Add(noteItem)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/items/"+noteItem.ID+"/file", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET note file returned %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Fatalf("Content-Type = %q, want text/plain", ct)
	}
	if !strings.Contains(rec.Body.String(), fullNote) {
		t.Fatalf("note file body did not contain full multi-line note")
	}

	if err := os.Remove(noteItem.Path); err != nil {
		t.Fatal(err)
	}
	recGone := httptest.NewRecorder()
	h.ServeHTTP(recGone, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/items/"+noteItem.ID+"/file", nil))
	if recGone.Code != http.StatusNotFound {
		t.Fatalf("GET missing note file returned %d, want 404", recGone.Code)
	}
}

func TestEmbeddedDesktopAssetsContainPolishControls(t *testing.T) {
	h, hub, _, _, _ := newTestDesktopHandler(t, context.Background())
	defer hub.Close()

	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/ui/" + testUIToken + "/", []string{"previewModal", "previewVideo", "previewAudio", "previewFileCard", "clearListBtn", "Same Wi-Fi required", "feedFadeBottom"}},
		{"/ui/" + testUIToken + "/assets/style.css", []string{".preview-modal", ".preview-file-card", ".feed-fade-bottom", ".remove-row-btn"}},
		{"/ui/" + testUIToken + "/assets/app.js", []string{"Text note", "openPreview", "classifyItem", "/dismiss", "/clear"}},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d, want 200", tc.path, rec.Code)
		}
		body := rec.Body.String()
		for _, w := range tc.want {
			if !strings.Contains(body, w) {
				t.Errorf("GET %s missing %q", tc.path, w)
			}
		}
	}
}

func TestDesktopCSPAndSafeFileServing(t *testing.T) {
	h, hub, _, _, dir := newTestDesktopHandler(t, context.Background())
	defer hub.Close()

	store, err := storage.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	// 1. UI root sets Content-Security-Policy.
	recUI := httptest.NewRecorder()
	h.ServeHTTP(recUI, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/", nil))
	if recUI.Code != http.StatusOK {
		t.Fatalf("GET UI root returned %d", recUI.Code)
	}
	if csp := recUI.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Fatalf("UI root CSP = %q, want default-src 'self'", csp)
	}

	// 2. HTML/SVG/PDF uploads cannot be served inline with active content-type.
	htmlItem, err := store.SaveFile("payload.html", "text/html", strings.NewReader("<html><script>alert(1)</script></html>"))
	if err != nil {
		t.Fatal(err)
	}
	svgItem, err := store.SaveFile("vector.svg", "image/svg+xml", strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	pdfItem, err := store.SaveFile("doc.pdf", "application/pdf", strings.NewReader("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"))
	if err != nil {
		t.Fatal(err)
	}
	// Real 1x1 PNG header/bytes.
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
		0x89,
	}
	pngItem, err := store.SaveFile("pixel.png", "application/octet-stream", strings.NewReader(string(pngBytes)))
	if err != nil {
		t.Fatal(err)
	}
	// Real RIFF WAVE header so http.DetectContentType sniffs audio/wave.
	wavBytes := []byte("RIFF\x24\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x40\x1f\x00\x00\x40\x1f\x00\x00\x01\x00\x08\x00data\x00\x00\x00\x00")
	wavItem, err := store.SaveFile("tone.wav", "audio/wav", strings.NewReader(string(wavBytes)))
	if err != nil {
		t.Fatal(err)
	}

	hub.Add(htmlItem)
	hub.Add(svgItem)
	hub.Add(pdfItem)
	hub.Add(pngItem)
	hub.Add(wavItem)

	for _, id := range []string{htmlItem.ID, svgItem.ID, pdfItem.ID} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/items/"+id+"/file", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET file %s returned %d", id, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
			t.Errorf("GET file %s Content-Type = %q, want application/octet-stream", id, ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); cd != "attachment" {
			t.Errorf("GET file %s Content-Disposition = %q, want attachment", id, cd)
		}
		if csp := rec.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; sandbox" {
			t.Errorf("GET file %s CSP = %q, want default-src 'none'; sandbox", id, csp)
		}
	}

	recPNG := httptest.NewRecorder()
	h.ServeHTTP(recPNG, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/items/"+pngItem.ID+"/file", nil))
	if recPNG.Code != http.StatusOK {
		t.Fatalf("GET real PNG returned %d", recPNG.Code)
	}
	if ct := recPNG.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("GET real PNG Content-Type = %q, want image/png", ct)
	}
	if cd := recPNG.Header().Get("Content-Disposition"); cd != "inline" {
		t.Errorf("GET real PNG Content-Disposition = %q, want inline", cd)
	}
	if csp := recPNG.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; sandbox" {
		t.Errorf("GET real PNG CSP = %q, want default-src 'none'; sandbox", csp)
	}

	recWAV := httptest.NewRecorder()
	h.ServeHTTP(recWAV, httptest.NewRequest(http.MethodGet, "/ui/"+testUIToken+"/items/"+wavItem.ID+"/file", nil))
	if recWAV.Code != http.StatusOK {
		t.Fatalf("GET real WAV returned %d", recWAV.Code)
	}
	if ct := recWAV.Header().Get("Content-Type"); ct != "audio/wave" {
		t.Errorf("GET real WAV Content-Type = %q, want audio/wave", ct)
	}
	if cd := recWAV.Header().Get("Content-Disposition"); cd != "inline" {
		t.Errorf("GET real WAV Content-Disposition = %q, want inline", cd)
	}
	if csp := recWAV.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; sandbox" {
		t.Errorf("GET real WAV CSP = %q, want default-src 'none'; sandbox", csp)
	}
}
