// Package storage saves uploaded files, photos, and quick text notes safely without overwrites.
package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ItemKind identifies whether a saved item is a file or a text note.
type ItemKind string

const (
	KindFile ItemKind = "file"
	KindNote ItemKind = "note"
)

const (
	maxFilenameStemRunes = 120
	maxFilenameExtRunes  = 16
	maxUniqueAttempts    = 10000
	maxPreviewRunes      = 120
)

// SavedItem describes a photo or note persisted to the drop directory.
type SavedItem struct {
	ID          string    `json:"id"`
	Kind        ItemKind  `json:"kind"`
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	Size        int64     `json:"size"`
	ContentType string    `json:"contentType"`
	Preview     string    `json:"preview,omitempty"`
	SavedAt     time.Time `json:"savedAt"`
}

// Store writes received files and notes into a target directory without overwriting existing files.
type Store struct {
	dir    string
	now    func() time.Time
	viewMu sync.Mutex
}

var reservedWindowsNames = map[string]struct{}{
	"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {}, "COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {}, "LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

var mimeToExtension = map[string]string{
	"image/jpeg":       ".jpg",
	"image/jpg":        ".jpg",
	"image/png":        ".png",
	"image/webp":       ".webp",
	"image/gif":        ".gif",
	"image/heic":       ".heic",
	"image/heif":       ".heif",
	"image/bmp":        ".bmp",
	"image/tiff":       ".tiff",
	"application/pdf":  ".pdf",
	"video/mp4":        ".mp4",
	"video/quicktime":  ".mov",
	"video/webm":       ".webm",
	"audio/mpeg":       ".mp3",
	"audio/mp4":        ".m4a",
	"audio/wav":        ".wav",
	"audio/wave":       ".wav",
	"audio/ogg":        ".ogg",
	"application/ogg":  ".ogg",
	"application/zip":  ".zip",
	"text/plain":       ".txt",
	"text/csv":         ".csv",
	"application/json": ".json",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   ".docx",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         ".xlsx",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": ".pptx",
}

// DefaultDir returns the default drop folder under the user's Downloads directory.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Downloads", "QuickDrop"), nil
}

// NewStore initializes a Store at dir, creating the directory if it does not exist.
func NewStore(dir string) (*Store, error) {
	cleaned := strings.TrimSpace(dir)
	if cleaned == "" {
		return nil, errors.New("drop directory cannot be empty")
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	return &Store{
		dir: abs,
		now: time.Now,
	}, nil
}

// Dir returns the resolved directory path used by the store.
func (s *Store) Dir() string {
	return s.dir
}

// SaveFile streams r into a unique non-existing file inside the dated store directory.
func (s *Store) SaveFile(originalName, contentType string, r io.Reader) (SavedItem, error) {
	if r == nil {
		return SavedItem{}, errors.New("reader cannot be nil")
	}

	now := s.now()
	targetDir := s.dayDir(now)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return SavedItem{}, err
	}

	stem, ext := normalizeFileParts(originalName, contentType, now)
	f, finalName, fullPath, err := s.createUniqueFile(targetDir, stem, ext)
	if err != nil {
		cleanupEmptySubdirs(targetDir, s.dir)
		return SavedItem{}, err
	}

	n, copyErr := io.Copy(f, r)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(fullPath)
		cleanupEmptySubdirs(targetDir, s.dir)
		return SavedItem{}, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(fullPath)
		cleanupEmptySubdirs(targetDir, s.dir)
		return SavedItem{}, closeErr
	}

	s.ensurePicturesFolderView(targetDir)

	ct := strings.TrimSpace(contentType)
	if ct == "" {
		ct = "application/octet-stream"
	}

	return SavedItem{
		ID:          newItemID(),
		Kind:        KindFile,
		Name:        finalName,
		Path:        fullPath,
		Size:        n,
		ContentType: ct,
		SavedAt:     now,
	}, nil
}

// SaveNote persists a non-empty text note as a timestamped UTF-8 .txt file.
func (s *Store) SaveNote(text string) (SavedItem, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return SavedItem{}, errors.New("note text cannot be empty")
	}

	now := s.now()
	targetDir := s.dayDir(now)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return SavedItem{}, err
	}

	stem := "note-" + now.Format("20060102-150405")
	f, finalName, fullPath, err := s.createUniqueFile(targetDir, stem, ".txt")
	if err != nil {
		cleanupEmptySubdirs(targetDir, s.dir)
		return SavedItem{}, err
	}

	payload := []byte(trimmed + "\n")
	n, writeErr := f.Write(payload)
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(fullPath)
		cleanupEmptySubdirs(targetDir, s.dir)
		return SavedItem{}, writeErr
	}
	if closeErr != nil {
		_ = os.Remove(fullPath)
		cleanupEmptySubdirs(targetDir, s.dir)
		return SavedItem{}, closeErr
	}

	s.ensurePicturesFolderView(targetDir)

	return SavedItem{
		ID:          newItemID(),
		Kind:        KindNote,
		Name:        finalName,
		Path:        fullPath,
		Size:        int64(n),
		ContentType: "text/plain; charset=utf-8",
		Preview:     buildPreview(trimmed),
		SavedAt:     now,
	}, nil
}

// SanitizeFilename strips directory paths, illegal Windows characters, and reserved device names.
func SanitizeFilename(raw string) string {
	base := extractBasename(raw)
	if base == "" || base == "." || base == ".." {
		return ""
	}

	var b strings.Builder
	b.Grow(len(base))
	for _, r := range base {
		if r < 0x20 || r == 0x7f {
			continue
		}
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}

	cleaned := strings.TrimSpace(b.String())
	cleaned = strings.TrimRight(cleaned, " .")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return ""
	}

	ext := filepath.Ext(cleaned)
	stem := strings.TrimSuffix(cleaned, ext)
	stem = strings.TrimRight(stem, " .")

	if ext != "" {
		ext = truncateRunes(ext, maxFilenameExtRunes)
	}
	if stem != "" {
		stem = truncateRunes(stem, maxFilenameStemRunes)
		stem = strings.TrimRight(stem, " .")
	}

	if stem == "" {
		if ext == "" {
			return ""
		}
		return ext
	}

	firstSeg := stem
	if dot := strings.IndexByte(stem, '.'); dot != -1 {
		firstSeg = stem[:dot]
	}
	firstSeg = strings.TrimRight(firstSeg, " ")
	if _, isReserved := reservedWindowsNames[strings.ToUpper(firstSeg)]; isReserved {
		stem = "_" + stem
	} else if strings.EqualFold(stem+ext, "desktop.ini") {
		stem = "_" + stem
	}

	return stem + ext
}

func normalizeFileParts(originalName, contentType string, now time.Time) (string, string) {
	sanitized := SanitizeFilename(originalName)
	ext := filepath.Ext(sanitized)
	stem := strings.TrimSuffix(sanitized, ext)

	if ext == "" {
		ext = extFromContentType(contentType)
	}
	if stem == "" {
		prefix := "file-"
		if isImageContentTypeOrExt(contentType, ext) {
			prefix = "photo-"
		}
		stem = prefix + now.Format("20060102-150405")
	}
	return stem, ext
}

func isImageContentTypeOrExt(contentType, ext string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if strings.HasPrefix(mediaType, "image/") {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".heic", ".heif", ".bmp", ".tiff", ".tif":
		return true
	default:
		return false
	}
}

func extFromContentType(contentType string) string {
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if ext, ok := mimeToExtension[mediaType]; ok {
		return ext
	}
	return ""
}

func (s *Store) dayDir(t time.Time) string {
	return filepath.Join(s.dir, t.Format("2006-01 Jan"), t.Format("02 Mon"))
}

func (s *Store) ensurePicturesFolderView(dir string) {
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	_ = configurePicturesFolder(dir)
}

func cleanupEmptySubdirs(targetDir, rootDir string) {
	cleanRoot := filepath.Clean(rootDir)
	for cur := filepath.Clean(targetDir); cur != cleanRoot && cur != "." && cur != string(filepath.Separator); {
		if err := os.Remove(cur); err != nil {
			return
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return
		}
		cur = parent
	}
}

func (s *Store) createUniqueFile(dir, stem, ext string) (*os.File, string, string, error) {
	baseStem, startNum, hasSuffix := splitNumericSuffix(stem)
	for i := 1; i <= maxUniqueAttempts; i++ {
		var candidate string
		switch {
		case i == 1:
			candidate = stem + ext
		case hasSuffix:
			candidate = fmt.Sprintf("%s (%d)%s", baseStem, startNum+i-1, ext)
		default:
			candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		fullPath := filepath.Join(dir, candidate)
		f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			return f, candidate, fullPath, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, "", "", err
		}
	}
	return nil, "", "", fmt.Errorf("could not allocate unique filename for %s%s", stem, ext)
}

func splitNumericSuffix(stem string) (string, int, bool) {
	if !strings.HasSuffix(stem, ")") {
		return "", 0, false
	}
	openIdx := strings.LastIndex(stem, " (")
	if openIdx <= 0 {
		return "", 0, false
	}
	numStr := stem[openIdx+2 : len(stem)-1]
	n, err := strconv.Atoi(numStr)
	if err != nil || n < 2 {
		return "", 0, false
	}
	return stem[:openIdx], n, true
}

func extractBasename(raw string) string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '/' || r == '\\'
	})
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max])
}

func buildPreview(text string) string {
	collapsed := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(collapsed) <= maxPreviewRunes {
		return collapsed
	}
	runes := []rune(collapsed)
	return string(runes[:maxPreviewRunes-3]) + "..."
}

func newItemID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
