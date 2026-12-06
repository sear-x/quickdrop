package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/sear-x/quickdrop/internal/clipboard"
	"github.com/sear-x/quickdrop/internal/server"
	"github.com/sear-x/quickdrop/internal/shell"
	"github.com/sear-x/quickdrop/internal/storage"
	"github.com/sear-x/quickdrop/internal/token"
)

const uiHeaderName = "X-QuickDrop-UI"

// Config configures the token-scoped loopback desktop UI handler.
type Config struct {
	UIToken     string
	PhoneURL    string
	DropDir     string
	QRSVG       string
	Assets      fs.FS
	Hub         *Hub
	Copier      clipboard.Copier
	Opener      shell.Opener
	ShutdownCtx context.Context
}

type stateResponse struct {
	PhoneURL string              `json:"phoneURL"`
	DropDir  string              `json:"dropDir"`
	QRSVG    string              `json:"qrSvg"`
	Items    []storage.SavedItem `json:"items"`
}

type actionResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// NewHandler constructs an HTTP handler scoped strictly to /ui/<uiToken>/.
func NewHandler(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w)

		if cfg.UIToken == "" || cfg.Assets == nil || cfg.Hub == nil {
			http.NotFound(w, r)
			return
		}

		providedToken, subpath, hasSlash, ok := parseScopedUIPath(r.URL.Path)
		if !ok || !token.Match(cfg.UIToken, providedToken) {
			http.NotFound(w, r)
			return
		}

		if !hasSlash && subpath == "" {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
				return
			}
			http.Redirect(w, r, "/ui/"+providedToken+"/", http.StatusFound)
			return
		}

		switch subpath {
		case "":
			serveStaticGET(w, r, cfg.Assets, "desktop/index.html", "text/html; charset=utf-8")
		case "assets/style.css":
			serveStaticGET(w, r, cfg.Assets, "desktop/style.css", "text/css; charset=utf-8")
		case "assets/app.js":
			serveStaticGET(w, r, cfg.Assets, "desktop/app.js", "application/javascript; charset=utf-8")
		case "state":
			if r.Method != http.MethodGet {
				methodNotAllowed(w, http.MethodGet)
				return
			}
			writeJSON(w, http.StatusOK, stateResponse{
				PhoneURL: cfg.PhoneURL,
				DropDir:  cfg.DropDir,
				QRSVG:    cfg.QRSVG,
				Items:    cfg.Hub.Items(),
			})
		case "events":
			if r.Method != http.MethodGet {
				methodNotAllowed(w, http.MethodGet)
				return
			}
			handleEvents(w, r, cfg)
		case "open-folder":
			if !requireUIActionPost(w, r) {
				return
			}
			if cfg.Opener == nil {
				writeActionError(w, http.StatusInternalServerError, "Folder opener is unavailable.")
				return
			}
			if err := cfg.Opener.OpenFolder(cfg.DropDir); err != nil {
				writeActionError(w, http.StatusInternalServerError, "Could not open drop folder.")
				return
			}
			writeJSON(w, http.StatusOK, actionResponse{
				OK:      true,
				Message: "Opened drop folder",
			})
		default:
			handleItemRoute(w, r, subpath, cfg)
		}
	})
}

func handleItemRoute(w http.ResponseWriter, r *http.Request, subpath string, cfg Config) {
	if !strings.HasPrefix(subpath, "items/") {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(subpath, "items/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}

	itemID, action := parts[0], parts[1]
	item, found := cfg.Hub.Find(itemID)
	if !found {
		if action == "file" {
			http.NotFound(w, r)
		} else {
			writeActionError(w, http.StatusNotFound, "Item not found.")
		}
		return
	}

	switch action {
	case "file":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
			return
		}
		info, err := os.Stat(item.Path)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		if item.ContentType != "" {
			w.Header().Set("Content-Type", item.ContentType)
		}
		w.Header().Set("Content-Disposition", "inline")
		http.ServeFile(w, r, item.Path)

	case "copy":
		if !requireUIActionPost(w, r) {
			return
		}
		if cfg.Copier == nil {
			writeActionError(w, http.StatusInternalServerError, "Clipboard is unavailable.")
			return
		}
		handleCopyItem(w, item, cfg.Copier)

	case "open-folder":
		if !requireUIActionPost(w, r) {
			return
		}
		if cfg.Opener == nil {
			writeActionError(w, http.StatusInternalServerError, "Folder opener is unavailable.")
			return
		}
		if err := cfg.Opener.RevealFile(item.Path, cfg.DropDir); err != nil {
			writeActionError(w, http.StatusInternalServerError, "Could not open folder.")
			return
		}
		writeJSON(w, http.StatusOK, actionResponse{
			OK:      true,
			Message: "Opened in Explorer",
		})

	default:
		http.NotFound(w, r)
	}
}

func handleCopyItem(w http.ResponseWriter, item storage.SavedItem, copier clipboard.Copier) {
	if item.Kind == storage.KindNote {
		text, err := readNoteText(item.Path)
		if err != nil {
			writeActionError(w, http.StatusInternalServerError, "Could not read note file.")
			return
		}
		if err := copier.CopyText(text); err != nil {
			writeActionError(w, http.StatusInternalServerError, "Could not copy note to clipboard.")
			return
		}
		writeJSON(w, http.StatusOK, actionResponse{
			OK:      true,
			Message: "Copied note to clipboard",
		})
		return
	}

	if err := copier.CopyImageFile(item.Path); err != nil {
		if errors.Is(err, clipboard.ErrUnsupportedImageFormat) {
			writeActionError(w, http.StatusUnprocessableEntity, "Cannot copy this file as an image. Use Open Folder.")
			return
		}
		if errors.Is(err, os.ErrNotExist) {
			writeActionError(w, http.StatusNotFound, "File no longer exists in drop folder.")
			return
		}
		writeActionError(w, http.StatusInternalServerError, "Could not copy photo to clipboard.")
		return
	}

	writeJSON(w, http.StatusOK, actionResponse{
		OK:      true,
		Message: "Copied photo to clipboard",
	})
}

func readNoteText(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, server.DefaultMaxNoteBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(raw)) > server.DefaultMaxNoteBytes {
		return "", errors.New("note file exceeds maximum allowed size")
	}

	text := string(raw)
	text = strings.TrimSuffix(text, "\r\n")
	text = strings.TrimSuffix(text, "\n")
	return text, nil
}

func handleEvents(w http.ResponseWriter, r *http.Request, cfg Config) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	_, _ = io.WriteString(w, ": ok\n\n")
	flusher.Flush()

	subCh, unsub := cfg.Hub.Subscribe()
	defer unsub()

	var shutdownDone <-chan struct{}
	if cfg.ShutdownCtx != nil {
		shutdownDone = cfg.ShutdownCtx.Done()
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case <-shutdownDone:
			return
		case item, open := <-subCh:
			if !open {
				return
			}
			payload, err := json.Marshal(item)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: item\ndata: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func requireUIActionPost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return false
	}
	if r.Header.Get(uiHeaderName) != "1" {
		writeActionError(w, http.StatusForbidden, "Missing desktop UI header.")
		return false
	}
	return true
}

func serveStaticGET(w http.ResponseWriter, r *http.Request, fsys fs.FS, name, contentType string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, http.MethodGet+", "+http.MethodHead)
		return
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func parseScopedUIPath(rawPath string) (tok string, subpath string, hasTrailingSlash bool, ok bool) {
	if !strings.HasPrefix(rawPath, "/ui/") {
		return "", "", false, false
	}
	rest := strings.TrimPrefix(rawPath, "/ui/")
	if rest == "" {
		return "", "", false, false
	}
	idx := strings.IndexByte(rest, '/')
	if idx == -1 {
		return rest, "", false, true
	}
	return rest[:idx], rest[idx+1:], true, true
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

func writeActionError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, actionResponse{
		OK:    false,
		Error: msg,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
