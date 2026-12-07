// Package server implements the token-scoped HTTP handler for local QuickDrop transfers.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sear-x/quickdrop/internal/storage"
	"github.com/sear-x/quickdrop/internal/token"
)

const (
	// DefaultMaxUploadBytes caps a single upload request at 256 MiB.
	DefaultMaxUploadBytes int64 = 256 << 20
	// DefaultMaxNoteBytes caps a quick text note field at 1 MiB.
	DefaultMaxNoteBytes int64 = 1 << 20
	// DefaultHeartbeatInterval is how often the phone SSE stream emits keepalive pings.
	DefaultHeartbeatInterval = 10 * time.Second
)

// Config configures the QuickDrop HTTP handler.
type Config struct {
	Token             string
	Store             *storage.Store
	Assets            fs.FS
	MaxUploadBytes    int64
	OnItemReceived    func(storage.SavedItem)
	ShutdownCtx       context.Context
	HeartbeatInterval time.Duration
}

type uploadedItem struct {
	ID          string           `json:"id"`
	Kind        storage.ItemKind `json:"kind"`
	Name        string           `json:"name"`
	Size        int64            `json:"size"`
	ContentType string           `json:"contentType"`
	Preview     string           `json:"preview,omitempty"`
	SavedAt     time.Time        `json:"savedAt"`
}

type uploadResponse struct {
	OK    bool           `json:"ok"`
	Items []uploadedItem `json:"items,omitempty"`
	Error string         `json:"error,omitempty"`
}

// Handler serves the token-scoped QuickDrop LAN HTTP endpoints and supports live token rotation.
type Handler struct {
	cfg      Config
	maxBytes int64

	mu        sync.RWMutex
	tok       string
	rotatedCh chan struct{}
}

// NewHandler constructs an HTTP handler scoped strictly to /s/<token>/.
func NewHandler(cfg Config) *Handler {
	maxBytes := cfg.MaxUploadBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxUploadBytes
	}

	return &Handler{
		cfg:       cfg,
		maxBytes:  maxBytes,
		tok:       cfg.Token,
		rotatedCh: make(chan struct{}),
	}
}

// Token returns the currently active session token.
func (h *Handler) Token() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.tok
}

// RotateToken switches the active session token to newToken and immediately disconnects active SSE clients.
func (h *Handler) RotateToken(newToken string) error {
	if !token.Valid(newToken) {
		return errors.New("invalid session token")
	}

	h.mu.Lock()
	h.tok = newToken
	old := h.rotatedCh
	h.rotatedCh = make(chan struct{})
	close(old)
	h.mu.Unlock()
	return nil
}

func (h *Handler) matchToken(provided string) (<-chan struct{}, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.tok == "" || !token.Match(h.tok, provided) {
		return nil, false
	}
	return h.rotatedCh, true
}

// ServeHTTP handles incoming LAN HTTP requests scoped to /s/<token>/.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)

	if h.cfg.Store == nil || h.cfg.Assets == nil {
		w.Header().Set("Connection", "close")
		http.NotFound(w, r)
		return
	}

	providedToken, subpath, hasSlash, ok := parseScopedPath(r.URL.Path)
	rotatedDone, matched := h.matchToken(providedToken)
	if !ok || !matched {
		w.Header().Set("Connection", "close")
		http.NotFound(w, r)
		return
	}

	if !hasSlash && subpath == "" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
			return
		}
		http.Redirect(w, r, "/s/"+providedToken+"/", http.StatusFound)
		return
	}

	switch subpath {
	case "":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
			return
		}
		serveAsset(w, h.cfg.Assets, "mobile/index.html", "text/html; charset=utf-8")
	case "assets/style.css":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
			return
		}
		serveAsset(w, h.cfg.Assets, "mobile/style.css", "text/css; charset=utf-8")
	case "assets/app.js":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
			return
		}
		serveAsset(w, h.cfg.Assets, "mobile/app.js", "application/javascript; charset=utf-8")
	case "health":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
			return
		}
		handleHealth(w, r)
	case "events":
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		handleEvents(w, r, h.cfg, rotatedDone)
	case "upload":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		handleUpload(w, r, h.cfg, h.maxBytes)
	default:
		http.NotFound(w, r)
	}
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.WriteString(w, "{\"ok\":true}\n")
}

func handleEvents(w http.ResponseWriter, r *http.Request, cfg Config, rotatedDone <-chan struct{}) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	if _, err := io.WriteString(w, "event: connected\ndata: {\"connected\":true}\n\n"); err != nil {
		return
	}
	flusher.Flush()

	interval := cfg.HeartbeatInterval
	if interval <= 0 {
		interval = DefaultHeartbeatInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var shutdownDone <-chan struct{}
	if cfg.ShutdownCtx != nil {
		shutdownDone = cfg.ShutdownCtx.Done()
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case <-rotatedDone:
			_, _ = io.WriteString(w, "event: closing\ndata: {\"reason\":\"revoked\"}\n\n")
			flusher.Flush()
			return
		case <-shutdownDone:
			_, _ = io.WriteString(w, "event: closing\ndata: {\"reason\":\"closed\"}\n\n")
			flusher.Flush()
			return
		case <-ticker.C:
			if _, err := io.WriteString(w, "event: ping\ndata: {}\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func handleUpload(w http.ResponseWriter, r *http.Request, cfg Config, maxBytes int64) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, uploadResponse{
			OK:    false,
			Error: "Invalid multipart upload request.",
		})
		return
	}

	var saved []storage.SavedItem
	var noteParts []string
	var totalNoteBytes int64

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cleanupSaved(saved, cfg.Store.Dir())
			if isMaxBytesError(err) {
				writeJSON(w, http.StatusRequestEntityTooLarge, uploadResponse{
					OK:    false,
					Error: "Upload exceeds the maximum allowed size.",
				})
				return
			}
			writeJSON(w, http.StatusBadRequest, uploadResponse{
				OK:    false,
				Error: "Failed to read uploaded data.",
			})
			return
		}

		item, noteText, status, errMsg := processPart(part, cfg.Store)
		_ = part.Close()
		if errMsg != "" {
			cleanupSaved(saved, cfg.Store.Dir())
			writeJSON(w, status, uploadResponse{
				OK:    false,
				Error: errMsg,
			})
			return
		}
		if item != nil {
			saved = append(saved, *item)
		}
		if noteText != "" {
			addedBytes := int64(len(noteText))
			if len(noteParts) > 0 {
				addedBytes += 2
			}
			if totalNoteBytes+addedBytes > DefaultMaxNoteBytes {
				cleanupSaved(saved, cfg.Store.Dir())
				writeJSON(w, http.StatusRequestEntityTooLarge, uploadResponse{
					OK:    false,
					Error: "Note exceeds the 1 MiB limit.",
				})
				return
			}
			totalNoteBytes += addedBytes
			noteParts = append(noteParts, noteText)
		}
	}

	if len(noteParts) > 0 {
		combined := strings.TrimSpace(strings.Join(noteParts, "\n\n"))
		if combined != "" {
			noteItem, err := cfg.Store.SaveNote(combined)
			if err != nil {
				cleanupSaved(saved, cfg.Store.Dir())
				writeJSON(w, http.StatusInternalServerError, uploadResponse{
					OK:    false,
					Error: "Could not save note to disk.",
				})
				return
			}
			saved = append(saved, noteItem)
		}
	}

	if len(saved) == 0 {
		writeJSON(w, http.StatusBadRequest, uploadResponse{
			OK:    false,
			Error: "Select at least one photo or enter a note.",
		})
		return
	}

	if cfg.OnItemReceived != nil {
		for _, item := range saved {
			cfg.OnItemReceived(item)
		}
	}

	respItems := make([]uploadedItem, len(saved))
	for i, item := range saved {
		respItems[i] = uploadedItem{
			ID:          item.ID,
			Kind:        item.Kind,
			Name:        item.Name,
			Size:        item.Size,
			ContentType: item.ContentType,
			Preview:     item.Preview,
			SavedAt:     item.SavedAt,
		}
	}

	writeJSON(w, http.StatusOK, uploadResponse{
		OK:    true,
		Items: respItems,
	})
}

func cleanupSaved(saved []storage.SavedItem, rootDir string) {
	cleanRoot := filepath.Clean(rootDir)
	for _, item := range saved {
		if item.Path == "" {
			continue
		}
		_ = os.Remove(item.Path)
		for cur := filepath.Clean(filepath.Dir(item.Path)); cur != cleanRoot && cur != "." && cur != string(filepath.Separator); {
			if err := os.Remove(cur); err != nil {
				break
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
}

func processPart(part *multipart.Part, store *storage.Store) (*storage.SavedItem, string, int, string) {
	fieldName := part.FormName()
	fileName := part.FileName()

	if fileName != "" || fieldName == "files" {
		if fileName == "" && fieldName == "files" {
			return nil, "", 0, ""
		}
		item, err := store.SaveFile(fileName, part.Header.Get("Content-Type"), part)
		if err != nil {
			if isMaxBytesError(err) {
				return nil, "", http.StatusRequestEntityTooLarge, "Upload exceeds the maximum allowed size."
			}
			return nil, "", http.StatusInternalServerError, "Could not save uploaded file."
		}
		return &item, "", 0, ""
	}

	if fieldName == "note" {
		raw, err := io.ReadAll(io.LimitReader(part, DefaultMaxNoteBytes+1))
		if err != nil {
			if isMaxBytesError(err) {
				return nil, "", http.StatusRequestEntityTooLarge, "Upload exceeds the maximum allowed size."
			}
			return nil, "", http.StatusBadRequest, "Failed to read note text."
		}
		if int64(len(raw)) > DefaultMaxNoteBytes {
			return nil, "", http.StatusRequestEntityTooLarge, "Note exceeds the 1 MiB limit."
		}
		return nil, strings.TrimSpace(string(raw)), 0, ""
	}

	return nil, "", 0, ""
}

func parseScopedPath(rawPath string) (tok string, subpath string, hasTrailingSlash bool, ok bool) {
	if !strings.HasPrefix(rawPath, "/s/") {
		return "", "", false, false
	}
	rest := strings.TrimPrefix(rawPath, "/s/")
	if rest == "" {
		return "", "", false, false
	}
	idx := strings.IndexByte(rest, '/')
	if idx == -1 {
		return rest, "", false, true
	}
	return rest[:idx], rest[idx+1:], true, true
}

func serveAsset(w http.ResponseWriter, fsys fs.FS, name, contentType string) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		http.NotFound(w, &http.Request{})
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
}

func writeJSON(w http.ResponseWriter, status int, payload uploadResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func isMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}
