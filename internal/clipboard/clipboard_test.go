package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
	"unicode/utf16"
)

func TestEncodeDIB24HeaderStrideAndPixels(t *testing.T) {
	// 3x2 image tests 4-byte row padding (3*3 = 9 bytes -> padded stride 12).
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	// Top row (y=0): red, green, blue
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	img.SetNRGBA(2, 0, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	// Bottom row (y=1): fully transparent (should composite to white), black, semi-transparent red
	img.SetNRGBA(0, 1, color.NRGBA{R: 12, G: 34, B: 56, A: 0})
	img.SetNRGBA(1, 1, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	img.SetNRGBA(2, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	dib, err := EncodeDIB24(img)
	if err != nil {
		t.Fatalf("EncodeDIB24 failed: %v", err)
	}

	const wantStride = 12
	const wantSize = 40 + wantStride*2
	if len(dib) != wantSize {
		t.Fatalf("len(dib) = %d, want %d", len(dib), wantSize)
	}

	if got := binary.LittleEndian.Uint32(dib[0:4]); got != 40 {
		t.Errorf("biSize = %d, want 40", got)
	}
	if got := int32(binary.LittleEndian.Uint32(dib[4:8])); got != 3 {
		t.Errorf("biWidth = %d, want 3", got)
	}
	if got := int32(binary.LittleEndian.Uint32(dib[8:12])); got != 2 {
		t.Errorf("biHeight = %d, want 2", got)
	}
	if got := binary.LittleEndian.Uint16(dib[12:14]); got != 1 {
		t.Errorf("biPlanes = %d, want 1", got)
	}
	if got := binary.LittleEndian.Uint16(dib[14:16]); got != 24 {
		t.Errorf("biBitCount = %d, want 24", got)
	}
	if got := binary.LittleEndian.Uint32(dib[20:24]); got != wantStride*2 {
		t.Errorf("biSizeImage = %d, want %d", got, wantStride*2)
	}

	// Bottom-up: DIB row 0 corresponds to source y=1.
	row0 := dib[40 : 40+wantStride]
	// Pixel (0, 1) transparent -> white (BGR: 255,255,255)
	if row0[0] != 255 || row0[1] != 255 || row0[2] != 255 {
		t.Errorf("DIB row0 pixel0 = BGR(%d,%d,%d), want (255,255,255)", row0[0], row0[1], row0[2])
	}
	// Pixel (1, 1) black -> BGR(0,0,0)
	if row0[3] != 0 || row0[4] != 0 || row0[5] != 0 {
		t.Errorf("DIB row0 pixel1 = BGR(%d,%d,%d), want (0,0,0)", row0[3], row0[4], row0[5])
	}

	// DIB row 1 corresponds to source y=0: red, green, blue -> BGR
	row1 := dib[40+wantStride : 40+wantStride*2]
	if row1[0] != 0 || row1[1] != 0 || row1[2] != 255 {
		t.Errorf("DIB row1 pixel0 (red) = BGR(%d,%d,%d), want (0,0,255)", row1[0], row1[1], row1[2])
	}
	if row1[3] != 0 || row1[4] != 255 || row1[5] != 0 {
		t.Errorf("DIB row1 pixel1 (green) = BGR(%d,%d,%d), want (0,255,0)", row1[3], row1[4], row1[5])
	}
	if row1[6] != 255 || row1[7] != 0 || row1[8] != 0 {
		t.Errorf("DIB row1 pixel2 (blue) = BGR(%d,%d,%d), want (255,0,0)", row1[6], row1[7], row1[8])
	}
}

func TestDecodeAndOrientImageFormatsAndEXIF(t *testing.T) {
	// 1. PNG
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatal(err)
	}
	decodedPNG, err := DecodeAndOrientImage(&pngBuf)
	if err != nil {
		t.Fatalf("DecodeAndOrientImage(PNG) failed: %v", err)
	}
	if decodedPNG.Bounds().Dx() != 4 || decodedPNG.Bounds().Dy() != 2 {
		t.Fatalf("PNG bounds = %v, want 4x2", decodedPNG.Bounds())
	}

	// 2. GIF
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, src, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeAndOrientImage(&gifBuf); err != nil {
		t.Fatalf("DecodeAndOrientImage(GIF) failed: %v", err)
	}

	// 3. JPEG with synthetic EXIF Orientation = 6 (90 deg CW).
	// Make a 16x8 image where top-left 8x8 quadrant is red and the rest is blue.
	rawImg := image.NewRGBA(image.Rect(0, 0, 16, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			if x < 8 {
				rawImg.Set(x, y, color.RGBA{R: 240, G: 10, B: 10, A: 255})
			} else {
				rawImg.Set(x, y, color.RGBA{R: 10, G: 10, B: 240, A: 255})
			}
		}
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, rawImg, &jpeg.Options{Quality: 98}); err != nil {
		t.Fatal(err)
	}
	jpgWithExif := injectEXIFOrientation(jpgBuf.Bytes(), 6)

	oriented, err := DecodeAndOrientImage(bytes.NewReader(jpgWithExif))
	if err != nil {
		t.Fatalf("DecodeAndOrientImage(JPEG+EXIF) failed: %v", err)
	}
	if oriented.Bounds().Dx() != 8 || oriented.Bounds().Dy() != 16 {
		t.Fatalf("oriented bounds = %dx%d, want 8x16", oriented.Bounds().Dx(), oriented.Bounds().Dy())
	}
	// After 90 deg CW rotation, left half (x<8, red) becomes top half (y<8, red).
	topR, _, topB, _ := oriented.At(4, 2).RGBA()
	botR, _, botB, _ := oriented.At(4, 12).RGBA()
	if topR <= topB {
		t.Errorf("expected top half to be red after orientation 6 rotation, got R=%d B=%d", topR, topB)
	}
	if botB <= botR {
		t.Errorf("expected bottom half to be blue after orientation 6 rotation, got R=%d B=%d", botR, botB)
	}

	// 4. Unsupported bytes -> ErrUnsupportedImageFormat
	_, err = DecodeAndOrientImage(bytes.NewBufferString("not an image at all"))
	if !errors.Is(err, ErrUnsupportedImageFormat) {
		t.Fatalf("expected ErrUnsupportedImageFormat, got %v", err)
	}
}

func TestNormalizeWindowsNewlines(t *testing.T) {
	got := NormalizeWindowsNewlines("a\nb\r\nc\n")
	want := "a\r\nb\r\nc\r\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEncodeDropFiles(t *testing.T) {
	if _, err := EncodeDropFiles(nil); err == nil {
		t.Fatal("expected error for empty path slice")
	}
	if _, err := EncodeDropFiles([]string{"   "}); err == nil {
		t.Fatal("expected error for blank path")
	}
	if _, err := EncodeDropFiles([]string{"bad\x00path.pdf"}); err == nil {
		t.Fatal("expected error for embedded NUL")
	}

	paths := []string{`C:\Users\me\Downloads\QuickDrop\report.pdf`, `C:\Users\me\Downloads\QuickDrop\clip.mp4`}
	buf, err := EncodeDropFiles(paths)
	if err != nil {
		t.Fatalf("EncodeDropFiles: %v", err)
	}

	if len(buf) < 24 {
		t.Fatalf("buffer too short: %d", len(buf))
	}
	if pFiles := binary.LittleEndian.Uint32(buf[0:4]); pFiles != 20 {
		t.Fatalf("pFiles = %d, want 20", pFiles)
	}
	if fWide := binary.LittleEndian.Uint32(buf[16:20]); fWide != 1 {
		t.Fatalf("fWide = %d, want 1", fWide)
	}

	payload := buf[20:]
	if len(payload)%2 != 0 {
		t.Fatalf("payload byte length %d is not even", len(payload))
	}
	u16 := make([]uint16, len(payload)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(payload[i*2:])
	}
	if len(u16) < 2 || u16[len(u16)-1] != 0 || u16[len(u16)-2] != 0 {
		t.Fatalf("expected double-NUL termination at end of UTF-16 payload")
	}

	var wantU16 []uint16
	for _, p := range paths {
		wantU16 = append(wantU16, utf16.Encode([]rune(p))...)
		wantU16 = append(wantU16, 0)
	}
	wantU16 = append(wantU16, 0)

	if len(u16) != len(wantU16) {
		t.Fatalf("utf16 len = %d, want %d", len(u16), len(wantU16))
	}
	for i := range wantU16 {
		if u16[i] != wantU16[i] {
			t.Fatalf("utf16[%d] = 0x%x, want 0x%x", i, u16[i], wantU16[i])
		}
	}
}

func TestDecodeAndOrientImageRejectsOversizedDimensions(t *testing.T) {
	var pngBuf bytes.Buffer
	pngBuf.Write([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})
	var ihdr [17]byte
	copy(ihdr[0:4], "IHDR")
	binary.BigEndian.PutUint32(ihdr[4:8], 20000)
	binary.BigEndian.PutUint32(ihdr[8:12], 20000)
	ihdr[12] = 8 // bit depth
	ihdr[13] = 2 // color type RGB

	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], 13)
	pngBuf.Write(lenBuf[:])
	pngBuf.Write(ihdr[:])
	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], crc32.ChecksumIEEE(ihdr[:]))
	pngBuf.Write(crcBuf[:])

	_, err := DecodeAndOrientImage(bytes.NewReader(pngBuf.Bytes()))
	if err == nil {
		t.Fatal("expected error for 20000x20000 image dimensions")
	}
	if errors.Is(err, ErrUnsupportedImageFormat) {
		t.Fatalf("expected dimension limit error, got ErrUnsupportedImageFormat: %v", err)
	}
}

func injectEXIFOrientation(jpegBytes []byte, orientation uint16) []byte {
	// Build minimal APP1 segment: FF E1 <len> "Exif\0\0" + Little-endian TIFF with 1 IFD0 entry (0x0112).
	tiff := make([]byte, 26)
	copy(tiff[0:2], "II")
	binary.LittleEndian.PutUint16(tiff[2:4], 0x002A)
	binary.LittleEndian.PutUint32(tiff[4:8], 8) // IFD0 starts at byte 8
	binary.LittleEndian.PutUint16(tiff[8:10], 1)
	binary.LittleEndian.PutUint16(tiff[10:12], 0x0112) // Orientation tag
	binary.LittleEndian.PutUint16(tiff[12:14], 3)      // SHORT
	binary.LittleEndian.PutUint32(tiff[14:18], 1)      // count
	binary.LittleEndian.PutUint16(tiff[18:20], orientation)
	binary.LittleEndian.PutUint32(tiff[22:26], 0) // next IFD offset

	payloadLen := 2 + 6 + len(tiff)
	app1 := make([]byte, 2+payloadLen)
	app1[0] = 0xFF
	app1[1] = 0xE1
	binary.BigEndian.PutUint16(app1[2:4], uint16(payloadLen))
	copy(app1[4:10], "Exif\x00\x00")
	copy(app1[10:], tiff)

	out := make([]byte, 0, len(jpegBytes)+len(app1))
	out = append(out, jpegBytes[:2]...)
	out = append(out, app1...)
	out = append(out, jpegBytes[2:]...)
	return out
}
