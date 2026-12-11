package server_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sear-x/quickdrop/internal/server"
	"github.com/sear-x/quickdrop/internal/storage"
	"github.com/sear-x/quickdrop/web"
)

const testToken = "test-session-token-123"

type apiResponse struct {
	OK    bool                `json:"ok"`
	Items []storage.SavedItem `json:"items"`
	Error string              `json:"error"`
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

func newTestServer(t *testing.T, maxBytes int64) (http.Handler, string, *[]storage.SavedItem) {
	t.Helper()
	dir := testTempDir(t)
	store, err := storage.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	var received []storage.SavedItem
	h := server.NewHandler(server.Config{
		Token:          testToken,
		Store:          store,
		Assets:         web.Assets,
		MaxUploadBytes: maxBytes,
		OnItemReceived: func(item storage.SavedItem) {
			received = append(received, item)
		},
	})
	return h, dir, &received
}

func TestTokenGatingAndAssets(t *testing.T) {
	h, _, _ := newTestServer(t, 0)

	unauthPaths := []string{
		"/",
		"/upload",
		"/s/",
		"/s/wrong-token/",
		"/s/wrong-token/assets/app.js",
		"/s/" + testToken + "/unknown",
	}
	for _, p := range unauthPaths {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s returned %d, want 404", p, rec.Code)
		}
	}

	reqNoSlash := httptest.NewRequest(http.MethodGet, "/s/"+testToken, nil)
	recNoSlash := httptest.NewRecorder()
	h.ServeHTTP(recNoSlash, reqNoSlash)
	if recNoSlash.Code != http.StatusFound {
		t.Fatalf("GET /s/<token> returned %d, want 302", recNoSlash.Code)
	}
	if loc := recNoSlash.Header().Get("Location"); loc != "/s/"+testToken+"/" {
		t.Fatalf("redirect Location = %q", loc)
	}

	validAssets := []struct {
		path   string
		want   []string
		forbid []string
	}{
		{"/s/" + testToken + "/", []string{"QuickDrop", "conn-spinner", "is-neutral", "lightboxFileCard"}, []string{`accept="image/*"`}},
		{"/s/" + testToken + "/assets/style.css", []string{"--accent", ".conn-spinner", ".clear-pill-btn.is-neutral", ".file-tile"}, nil},
		{"/s/" + testToken + "/assets/app.js", []string{"FormData", "Offline · Reconnecting...", "is-reconnecting", "getFileCategory"}, nil},
	}
	for _, tc := range validAssets {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d, want 200", tc.path, rec.Code)
		}
		for _, want := range tc.want {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("GET %s body missing %q", tc.path, want)
			}
		}
		for _, forbid := range tc.forbid {
			if strings.Contains(rec.Body.String(), forbid) {
				t.Errorf("GET %s body unexpectedly contains %q", tc.path, forbid)
			}
		}
	}
}

func TestUploadPhotosAndNote(t *testing.T) {
	h, dir, received := newTestServer(t, 0)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)

	p1, err := mw.CreateFormFile("files", "sunset.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = p1.Write([]byte("jpeg-bytes-1"))

	p2, err := mw.CreateFormFile("files", "beach.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = p2.Write([]byte("png-bytes-2"))

	if err := mw.WriteField("note", "Meet at 6pm"); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/s/"+testToken+"/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST upload returned %d: %s", rec.Code, rec.Body.String())
	}

	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.OK || len(resp.Items) != 3 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if strings.Contains(rec.Body.String(), dir) || strings.Contains(rec.Body.String(), `"path"`) {
		t.Fatalf("LAN upload response leaked server filesystem path: %s", rec.Body.String())
	}
	if len(*received) != 3 {
		t.Fatalf("OnItemReceived count = %d, want 3", len(*received))
	}

	savedTime := resp.Items[0].SavedAt
	expectedDayDir := filepath.Join(dir, savedTime.Format("2006-01 Jan"), savedTime.Format("02 Mon"))

	got1, err := os.ReadFile(filepath.Join(expectedDayDir, "sunset.jpg"))
	if err != nil || string(got1) != "jpeg-bytes-1" {
		t.Fatalf("sunset.jpg mismatch: %q err=%v", string(got1), err)
	}
	got2, err := os.ReadFile(filepath.Join(expectedDayDir, "beach.png"))
	if err != nil || string(got2) != "png-bytes-2" {
		t.Fatalf("beach.png mismatch: %q err=%v", string(got2), err)
	}
	gotNote, err := os.ReadFile((*received)[2].Path)
	if err != nil || string(gotNote) != "Meet at 6pm\n" {
		t.Fatalf("note file mismatch: %q err=%v", string(gotNote), err)
	}
	if filepath.Dir((*received)[2].Path) != expectedDayDir {
		t.Fatalf("note dir = %q, want %q", filepath.Dir((*received)[2].Path), expectedDayDir)
	}

	// Re-upload sunset.jpg and ensure the original is preserved.
	var bodyDup bytes.Buffer
	mwDup := multipart.NewWriter(&bodyDup)
	pDup, _ := mwDup.CreateFormFile("files", "sunset.jpg")
	_, _ = pDup.Write([]byte("jpeg-bytes-new"))
	_ = mwDup.Close()

	reqDup := httptest.NewRequest(http.MethodPost, "/s/"+testToken+"/upload", &bodyDup)
	reqDup.Header.Set("Content-Type", mwDup.FormDataContentType())
	recDup := httptest.NewRecorder()
	h.ServeHTTP(recDup, reqDup)
	if recDup.Code != http.StatusOK {
		t.Fatalf("duplicate upload returned %d", recDup.Code)
	}

	origAfter, _ := os.ReadFile(filepath.Join(expectedDayDir, "sunset.jpg"))
	dupAfter, _ := os.ReadFile(filepath.Join(expectedDayDir, "sunset (2).jpg"))
	if string(origAfter) != "jpeg-bytes-1" || string(dupAfter) != "jpeg-bytes-new" {
		t.Fatalf("overwrite check failed: orig=%q dup=%q", string(origAfter), string(dupAfter))
	}
}

func TestUploadMixedFileTypes(t *testing.T) {
	h, _, received := newTestServer(t, 0)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)

	files := []struct {
		name    string
		content string
	}{
		{"report.pdf", "%PDF-1.7 sample"},
		{"clip.mp4", "fake-mp4-stream"},
		{"archive.zip", "PK\x03\x04zip"},
		{"notes.txt", "hello plain text"},
	}
	for _, f := range files {
		part, err := mw.CreateFormFile("files", f.name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write([]byte(f.content))
	}
	if err := mw.WriteField("note", "Attached mixed files"); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/s/"+testToken+"/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST upload returned %d: %s", rec.Code, rec.Body.String())
	}

	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.OK || len(resp.Items) != 5 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if len(*received) != 5 {
		t.Fatalf("OnItemReceived count = %d, want 5", len(*received))
	}

	for i, f := range files {
		got, err := os.ReadFile((*received)[i].Path)
		if err != nil || string(got) != f.content {
			t.Fatalf("saved %s mismatch: %q err=%v", f.name, string(got), err)
		}
	}
	gotNote, err := os.ReadFile((*received)[4].Path)
	if err != nil || string(gotNote) != "Attached mixed files\n" {
		t.Fatalf("note mismatch: %q err=%v", string(gotNote), err)
	}
}

func TestUploadValidationAndSizeLimit(t *testing.T) {
	t.Run("empty upload returns 400", func(t *testing.T) {
		h, _, _ := newTestServer(t, 0)

		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("note", "   ")
		_ = mw.Close()

		req := httptest.NewRequest(http.MethodPost, "/s/"+testToken+"/upload", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400 (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("oversized upload returns 413", func(t *testing.T) {
		h, dir, _ := newTestServer(t, 256)

		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		p, _ := mw.CreateFormFile("files", "large.jpg")
		_, _ = p.Write(bytes.Repeat([]byte("a"), 1024))
		_ = mw.Close()

		req := httptest.NewRequest(http.MethodPost, "/s/"+testToken+"/upload", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("got %d, want 413 (%s)", rec.Code, rec.Body.String())
		}

		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected no partial files left behind, found %d", len(entries))
		}
	})

	t.Run("multiple note parts exceeding 1 MiB total return 413", func(t *testing.T) {
		h, dir, received := newTestServer(t, 0)

		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		chunk := strings.Repeat("a", 600*1024)
		_ = mw.WriteField("note", chunk)
		_ = mw.WriteField("note", chunk)
		_ = mw.Close()

		req := httptest.NewRequest(http.MethodPost, "/s/"+testToken+"/upload", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("got %d, want 413 (%s)", rec.Code, rec.Body.String())
		}
		if len(*received) != 0 {
			t.Fatalf("expected 0 received items, got %d", len(*received))
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected no files left behind, found %d", len(entries))
		}
	})

	t.Run("partial multi-file failure cleans up earlier saved files", func(t *testing.T) {
		h, dir, received := newTestServer(t, 512)

		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		p1, _ := mw.CreateFormFile("files", "first.jpg")
		_, _ = p1.Write([]byte("small"))
		p2, _ := mw.CreateFormFile("files", "second.jpg")
		_, _ = p2.Write(bytes.Repeat([]byte("b"), 2048))
		_ = mw.Close()

		req := httptest.NewRequest(http.MethodPost, "/s/"+testToken+"/upload", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("got %d, want 413 (%s)", rec.Code, rec.Body.String())
		}
		if len(*received) != 0 {
			t.Fatalf("expected 0 received callbacks on failed upload, got %d", len(*received))
		}
		var leftover []string
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !d.IsDir() && !strings.EqualFold(d.Name(), "desktop.ini") {
				leftover = append(leftover, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(leftover) != 0 {
			t.Fatalf("expected earlier uploaded files to be removed, found %v", leftover)
		}
	})
}

func TestSecurityHeadersSet(t *testing.T) {
	h, _, _ := newTestServer(t, 0)
	for _, p := range []string{"/s/" + testToken + "/", "/s/" + testToken + "/health"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d, want 200", p, rec.Code)
		}
		if csp := rec.Header().Get("Content-Security-Policy"); csp == "" {
			t.Errorf("GET %s missing Content-Security-Policy header", p)
		}
	}
}

type sseRecorder struct {
	header     http.Header
	pw         *io.PipeWriter
	statusOnce sync.Once
	statusCh   chan int
}

func newSSERecorder() (*sseRecorder, *io.PipeReader) {
	pr, pw := io.Pipe()
	return &sseRecorder{
		header:   make(http.Header),
		pw:       pw,
		statusCh: make(chan int, 1),
	}, pr
}

func (w *sseRecorder) Header() http.Header { return w.header }

func (w *sseRecorder) WriteHeader(code int) {
	w.statusOnce.Do(func() {
		w.statusCh <- code
	})
}

func (w *sseRecorder) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.pw.Write(p)
}

func (w *sseRecorder) Flush() {}

func TestHealthAndEventsEndpoints(t *testing.T) {
	dir := testTempDir(t)
	store, err := storage.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	h := server.NewHandler(server.Config{
		Token:             testToken,
		Store:             store,
		Assets:            web.Assets,
		ShutdownCtx:       ctx,
		HeartbeatInterval: 20 * time.Millisecond,
	})

	// Token gating and method checks on /health and /events.
	for _, path := range []string{"/s/wrong/health", "/s/wrong/events"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s returned %d, want 404", path, rec.Code)
		}
	}
	for _, path := range []string{"/s/" + testToken + "/health", "/s/" + testToken + "/events"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("POST %s returned %d, want 405", path, rec.Code)
		}
	}

	recHealth := httptest.NewRecorder()
	h.ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, "/s/"+testToken+"/health", nil))
	if recHealth.Code != http.StatusOK || !strings.Contains(recHealth.Body.String(), `"ok":true`) {
		t.Fatalf("GET health returned %d body=%q", recHealth.Code, recHealth.Body.String())
	}

	// SSE lifecycle: connected -> ping -> closing on ShutdownCtx cancellation.
	rw, pr := newSSERecorder()
	defer pr.Close()

	reqCtx, reqCancel := context.WithCancel(context.Background())
	defer reqCancel()
	req := httptest.NewRequest(http.MethodGet, "/s/"+testToken+"/events", nil).WithContext(reqCtx)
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

	lineCh := make(chan string, 32)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		scanner := bufio.NewScanner(pr)
		for scanner.Scan() {
			lineCh <- scanner.Text()
		}
	}()

	waitForLine := func(want string) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case line := <-lineCh:
				if line == want {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for SSE line %q", want)
			}
		}
	}

	waitForLine("event: connected")
	waitForLine("event: ping")

	cancel()
	waitForLine("event: closing")

	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("SSE handler did not exit promptly after ShutdownCtx cancel")
	}
	select {
	case <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("SSE reader did not close promptly")
	}
}

func TestRotateTokenDisconnectsClientsAndRejectsOldToken(t *testing.T) {
	dir := testTempDir(t)
	store, err := storage.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	h := server.NewHandler(server.Config{
		Token:             testToken,
		Store:             store,
		Assets:            web.Assets,
		ShutdownCtx:       ctx,
		HeartbeatInterval: 200 * time.Millisecond,
	})

	startSSE := func(tok string) (chan string, chan struct{}, chan struct{}, *io.PipeReader) {
		rw, pr := newSSERecorder()
		reqCtx, reqCancel := context.WithCancel(context.Background())
		t.Cleanup(reqCancel)
		req := httptest.NewRequest(http.MethodGet, "/s/"+tok+"/events", nil).WithContext(reqCtx)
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

		lineCh := make(chan string, 32)
		readDone := make(chan struct{})
		go func() {
			defer close(readDone)
			scanner := bufio.NewScanner(pr)
			for scanner.Scan() {
				lineCh <- scanner.Text()
			}
		}()
		return lineCh, handlerDone, readDone, pr
	}

	waitForLine := func(lineCh <-chan string, want string) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case line := <-lineCh:
				if line == want {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for SSE line %q", want)
			}
		}
	}

	// 1. Connect SSE client on initial token.
	lines1, handlerDone1, readDone1, pr1 := startSSE(testToken)
	defer pr1.Close()
	waitForLine(lines1, "event: connected")

	// 2. Invalid rotations must fail and leave active token untouched.
	for _, bad := range []string{"", "short", "bad/token-123456"} {
		if err := h.RotateToken(bad); err == nil {
			t.Fatalf("RotateToken(%q) succeeded, want error", bad)
		}
	}
	if h.Token() != testToken {
		t.Fatalf("Token() = %q, want %q", h.Token(), testToken)
	}

	// 3. Rotate to a valid new token -> old SSE client must immediately receive closing/revoked.
	newToken := "rotated-token-value-456"
	if err := h.RotateToken(newToken); err != nil {
		t.Fatalf("RotateToken(%q): %v", newToken, err)
	}
	if h.Token() != newToken {
		t.Fatalf("Token() = %q, want %q", h.Token(), newToken)
	}

	waitForLine(lines1, "event: closing")
	waitForLine(lines1, `data: {"reason":"revoked"}`)

	select {
	case <-handlerDone1:
	case <-time.After(2 * time.Second):
		t.Fatal("old SSE handler did not exit promptly after RotateToken")
	}
	select {
	case <-readDone1:
	case <-time.After(2 * time.Second):
		t.Fatal("old SSE reader did not close promptly after RotateToken")
	}

	// 4. Old token endpoints must return 404 with Connection: close.
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/s/" + testToken + "/"},
		{http.MethodGet, "/s/" + testToken + "/health"},
		{http.MethodGet, "/s/" + testToken + "/events"},
		{http.MethodPost, "/s/" + testToken + "/upload"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s returned %d, want 404", tc.method, tc.path, rec.Code)
		}
		if gotConn := rec.Header().Get("Connection"); gotConn != "close" {
			t.Errorf("%s %s Connection header = %q, want close", tc.method, tc.path, gotConn)
		}
	}

	// 5. New token endpoints succeed.
	for _, path := range []string{"/s/" + newToken + "/", "/s/" + newToken + "/health"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d, want 200", path, rec.Code)
		}
	}

	// 6. New SSE client receives closing/closed on normal shutdown.
	lines2, handlerDone2, readDone2, pr2 := startSSE(newToken)
	defer pr2.Close()
	waitForLine(lines2, "event: connected")

	cancel()
	waitForLine(lines2, "event: closing")
	waitForLine(lines2, `data: {"reason":"closed"}`)

	select {
	case <-handlerDone2:
	case <-time.After(2 * time.Second):
		t.Fatal("new SSE handler did not exit promptly after ShutdownCtx cancel")
	}
	select {
	case <-readDone2:
	case <-time.After(2 * time.Second):
		t.Fatal("new SSE reader did not close promptly after ShutdownCtx cancel")
	}
}
