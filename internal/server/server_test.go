package server_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func newTestServer(t *testing.T, maxBytes int64) (http.Handler, string, *[]storage.SavedItem) {
	t.Helper()
	dir := t.TempDir()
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
		path string
		want string
	}{
		{"/s/" + testToken + "/", "QuickDrop"},
		{"/s/" + testToken + "/assets/style.css", "--accent"},
		{"/s/" + testToken + "/assets/app.js", "FormData"},
	}
	for _, tc := range validAssets {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d, want 200", tc.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("GET %s body missing %q", tc.path, tc.want)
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
	if len(*received) != 3 {
		t.Fatalf("OnItemReceived count = %d, want 3", len(*received))
	}

	got1, err := os.ReadFile(filepath.Join(dir, "sunset.jpg"))
	if err != nil || string(got1) != "jpeg-bytes-1" {
		t.Fatalf("sunset.jpg mismatch: %q err=%v", string(got1), err)
	}
	got2, err := os.ReadFile(filepath.Join(dir, "beach.png"))
	if err != nil || string(got2) != "png-bytes-2" {
		t.Fatalf("beach.png mismatch: %q err=%v", string(got2), err)
	}
	gotNote, err := os.ReadFile(resp.Items[2].Path)
	if err != nil || string(gotNote) != "Meet at 6pm\n" {
		t.Fatalf("note file mismatch: %q err=%v", string(gotNote), err)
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

	origAfter, _ := os.ReadFile(filepath.Join(dir, "sunset.jpg"))
	dupAfter, _ := os.ReadFile(filepath.Join(dir, "sunset (2).jpg"))
	if string(origAfter) != "jpeg-bytes-1" || string(dupAfter) != "jpeg-bytes-new" {
		t.Fatalf("overwrite check failed: orig=%q dup=%q", string(origAfter), string(dupAfter))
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
}
