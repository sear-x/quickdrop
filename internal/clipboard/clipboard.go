// Package clipboard writes text notes and decoded images to the system clipboard.
package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"strings"
	"unicode/utf16"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const (
	maxDecodeBytes    = 256 << 20
	maxImageDimension = 16384
	maxImagePixels    = 100_000_000
)

// ErrUnsupportedImageFormat is returned when a file cannot be decoded into a clipboard bitmap.
var ErrUnsupportedImageFormat = errors.New("unsupported image format")

// Copier writes text, image bitmaps, or file references onto the OS clipboard.
type Copier interface {
	CopyText(text string) error
	CopyImageFile(path string) error
	CopyFile(path string) error
}

// DecodeAndOrientImage reads an image from r, decodes it, and applies JPEG EXIF orientation if present.
func DecodeAndOrientImage(r io.Reader) (image.Image, error) {
	if r == nil {
		return nil, errors.New("image reader cannot be nil")
	}

	raw, err := io.ReadAll(io.LimitReader(r, maxDecodeBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maxDecodeBytes {
		return nil, errors.New("image exceeds maximum decode size")
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		if errors.Is(err, image.ErrFormat) {
			return nil, fmt.Errorf("%w: %v", ErrUnsupportedImageFormat, err)
		}
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImageDimension || cfg.Height > maxImageDimension || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, fmt.Errorf("image dimensions (%dx%d) exceed maximum allowed size", cfg.Width, cfg.Height)
	}

	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		if errors.Is(err, image.ErrFormat) {
			return nil, fmt.Errorf("%w: %v", ErrUnsupportedImageFormat, err)
		}
		return nil, err
	}

	orientation := readJPEGExifOrientation(raw)
	return applyOrientation(img, orientation), nil
}

// EncodeDIB24 encodes img as a Windows CF_DIB (40-byte BITMAPINFOHEADER + 24-bit bottom-up BGR pixels).
// Alpha is composited over solid white so transparent PNGs/WebPs paste cleanly in legacy Win32 apps.
func EncodeDIB24(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, errors.New("image cannot be nil")
	}
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w <= 0 || h <= 0 {
		return nil, errors.New("image has empty bounds")
	}
	if w > maxImageDimension || h > maxImageDimension || int64(w)*int64(h) > maxImagePixels {
		return nil, fmt.Errorf("image dimensions (%dx%d) exceed maximum allowed size", w, h)
	}

	stride := ((w*3 + 3) / 4) * 4
	imageSize := stride * h
	buf := make([]byte, 40+imageSize)

	binary.LittleEndian.PutUint32(buf[0:4], 40)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(int32(w)))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(int32(h)))
	binary.LittleEndian.PutUint16(buf[12:14], 1)
	binary.LittleEndian.PutUint16(buf[14:16], 24)
	binary.LittleEndian.PutUint32(buf[16:20], 0) // BI_RGB
	binary.LittleEndian.PutUint32(buf[20:24], uint32(imageSize))

	pixels := buf[40:]
	for row := 0; row < h; row++ {
		sy := b.Max.Y - 1 - row
		rowStart := row * stride
		for col := 0; col < w; col++ {
			r, g, bl, a := img.At(b.Min.X+col, sy).RGBA()
			off := rowStart + col*3
			pixels[off] = compositeChannelOverWhite(bl, a)
			pixels[off+1] = compositeChannelOverWhite(g, a)
			pixels[off+2] = compositeChannelOverWhite(r, a)
		}
	}

	return buf, nil
}

// EncodePNG encodes img as PNG bytes suitable for the registered Windows "PNG" clipboard format.
func EncodePNG(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, errors.New("image cannot be nil")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// NormalizeWindowsNewlines converts lone LF line endings into CRLF without doubling existing CRLF.
func NormalizeWindowsNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

// EncodeDropFiles encodes file paths as a Windows CF_HDROP DROPFILES buffer (Unicode UTF-16LE).
func EncodeDropFiles(paths []string) ([]byte, error) {
	if len(paths) == 0 {
		return nil, errors.New("at least one file path is required")
	}

	const dropFilesHeaderSize = 20
	var utf16Units []uint16
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			return nil, errors.New("file path cannot be empty")
		}
		if strings.ContainsRune(p, 0) {
			return nil, errors.New("file path cannot contain NUL characters")
		}
		utf16Units = append(utf16Units, utf16.Encode([]rune(p))...)
		utf16Units = append(utf16Units, 0)
	}
	utf16Units = append(utf16Units, 0)

	buf := make([]byte, dropFilesHeaderSize+len(utf16Units)*2)
	binary.LittleEndian.PutUint32(buf[0:4], dropFilesHeaderSize) // pFiles
	binary.LittleEndian.PutUint32(buf[16:20], 1)                 // fWide = TRUE

	for i, u := range utf16Units {
		binary.LittleEndian.PutUint16(buf[dropFilesHeaderSize+i*2:], u)
	}
	return buf, nil
}

func compositeChannelOverWhite(premult, alpha uint32) byte {
	// Premultiplied channel + remaining white background (1 - alpha).
	v := premult + (0xffff - alpha)
	if v > 0xffff {
		v = 0xffff
	}
	return byte((v + 128) / 257)
}
