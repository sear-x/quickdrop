// Package server implements the token-scoped HTTP handler for local QuickDrop transfers.
package server

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/sear-x/quickdrop/internal/storage"
	"github.com/sear-x/quickdrop/internal/token"
)

const (
	// DefaultMaxUploadBytes caps a single upload request at 256 MiB.
	DefaultMaxUploadBytes int64 = 256 << 20
	// DefaultMaxNoteBytes caps a quick text note field at 1 MiB.
	DefaultMaxNoteBytes int64 = 1 << 20
)

// Config configures the QuickDrop HTTP handler.
type Config struct {
	Token          string
	Store          *storage.Store
	Assets         fs.FS
	MaxUploadBytes int64
	OnItemReceived func(storage.SavedItem)
}

type uploadResponse struct {
	OK    bool                `json:"ok"`
	Items []storage.SavedItem `json:"items,omitempty"`
	Error string              `json:"error,omitempty"`
}

// NewHandler constructs an HTTP handler scoped strictly to /s/<token>/.
func NewHandler(cfg Config) http.Handler {
	maxBytes := cfg.MaxUploadBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxUploadBytes
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w)

		if cfg.Token == "" || cfg.Store == nil || cfg.Assets == nil {
			http.NotFound(w, r)
			return
		}

		providedToken, subpath, hasSlash, ok := parseScopedPath(r.URL.Path)
		if !ok || !token.Match(cfg.Token, providedToken) {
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
			serveAsset(w, cfg.Assets, "mobile/index.html", "text/html; charset=utf-8")
		case "assets/style.css":
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
				return
			}
			serveAsset(w, cfg.Assets, "mobile/style.css", "text/css; charset=utf-8")
		case "assets/app.js":
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
				return
			}
			serveAsset(w, cfg.Assets, "mobile/app.js", "application/javascript; charset=utf-8")
		case "upload":
			if r.Method != http.MethodPost {
				methodNotAllowed(w, http.MethodPost)
				return
			}
			handleUpload(w, r, cfg, maxBytes)
		default:
			http.NotFound(w, r)
		}
	})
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

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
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
			noteParts = append(noteParts, noteText)
		}
	}

	if len(noteParts) > 0 {
		combined := strings.TrimSpace(strings.Join(noteParts, "\n\n"))
		if combined != "" {
			noteItem, err := cfg.Store.SaveNote(combined)
			if err != nil {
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

	writeJSON(w, http.StatusOK, uploadResponse{
		OK:    true,
		Items: saved,
	})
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
