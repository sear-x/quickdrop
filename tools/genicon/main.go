// Command genicon generates QuickDrop's multi-resolution .ico and Windows COFF .syso resource files.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

const (
	coffMachineAMD64 uint16 = 0x8664
	coffMachineARM64 uint16 = 0xAA64

	relocAMD64Addr32NB uint16 = 0x0003
	relocARM64Addr32NB uint16 = 0x0002

	rtIcon      uint32 = 3
	rtGroupIcon uint32 = 14
	langENUS    uint32 = 0x0409
)

var iconSizes = []int{16, 24, 32, 48, 64, 256}

type icoFrame struct {
	size    int
	icoData []byte
}

func main() {
	verify := flag.Bool("verify", false, "verify committed icon and resource files match the generator output")
	flag.Parse()

	if *verify {
		if err := verifyArtifacts("."); err != nil {
			log.Fatalf("verify icon assets: %v", err)
		}
		fmt.Printf("Verified icon assets (%d frames): quickdrop.ico, amd64.syso, arm64.syso\n", len(iconSizes))
		return
	}

	frames := make([]icoFrame, 0, len(iconSizes))
	for _, sz := range iconSizes {
		img := renderIcon(sz)
		var payload []byte
		var err error
		if sz >= 256 {
			payload, err = encodePNG(img)
		} else {
			payload = encodeDIB32(img)
		}
		if err != nil {
			log.Fatalf("encode %dx%d frame: %v", sz, sz, err)
		}
		frames = append(frames, icoFrame{size: sz, icoData: payload})
	}

	icoBytes := encodeICO(frames)
	if err := writeArtifact(filepath.Join("assets", "icon", "quickdrop.ico"), icoBytes); err != nil {
		log.Fatalf("write quickdrop.ico: %v", err)
	}

	amd64Syso, err := encodeResourceCOFF(coffMachineAMD64, relocAMD64Addr32NB, frames)
	if err != nil {
		log.Fatalf("encode amd64 syso: %v", err)
	}
	if err := writeArtifact(filepath.Join("cmd", "quickdrop", "resource_windows_amd64.syso"), amd64Syso); err != nil {
		log.Fatalf("write amd64 syso: %v", err)
	}

	arm64Syso, err := encodeResourceCOFF(coffMachineARM64, relocARM64Addr32NB, frames)
	if err != nil {
		log.Fatalf("encode arm64 syso: %v", err)
	}
	if err := writeArtifact(filepath.Join("cmd", "quickdrop", "resource_windows_arm64.syso"), arm64Syso); err != nil {
		log.Fatalf("write arm64 syso: %v", err)
	}

	fmt.Printf("Generated icon assets (%d frames): quickdrop.ico (%d B), amd64.syso (%d B), arm64.syso (%d B)\n",
		len(frames), len(icoBytes), len(amd64Syso), len(arm64Syso))
}

func writeArtifact(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func verifyArtifacts(root string) error {
	icoPath := filepath.Join(root, "assets", "icon", "quickdrop.ico")
	amd64Path := filepath.Join(root, "cmd", "quickdrop", "resource_windows_amd64.syso")
	arm64Path := filepath.Join(root, "cmd", "quickdrop", "resource_windows_arm64.syso")

	icoBytes, err := os.ReadFile(icoPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", icoPath, err)
	}
	amd64Bytes, err := os.ReadFile(amd64Path)
	if err != nil {
		return fmt.Errorf("read %s: %w", amd64Path, err)
	}
	arm64Bytes, err := os.ReadFile(arm64Path)
	if err != nil {
		return fmt.Errorf("read %s: %w", arm64Path, err)
	}

	headerLen := 6 + len(iconSizes)*16
	if len(icoBytes) < headerLen {
		return fmt.Errorf("quickdrop.ico too small: %d bytes", len(icoBytes))
	}
	if binary.LittleEndian.Uint16(icoBytes[0:2]) != 0 || binary.LittleEndian.Uint16(icoBytes[2:4]) != 1 {
		return fmt.Errorf("quickdrop.ico invalid ICONDIR header")
	}
	if count := int(binary.LittleEndian.Uint16(icoBytes[4:6])); count != len(iconSizes) {
		return fmt.Errorf("quickdrop.ico entry count = %d, want %d", count, len(iconSizes))
	}

	verifiedFrames := make([]icoFrame, 0, len(iconSizes))
	for i, sz := range iconSizes {
		entry := icoBytes[6+i*16 : 6+(i+1)*16]
		wantDim := uint8(sz)
		if sz >= 256 {
			wantDim = 0
		}
		if entry[0] != wantDim || entry[1] != wantDim {
			return fmt.Errorf("frame %d (%dpx) dimensions = (%d,%d), want (%d,%d)", i, sz, entry[0], entry[1], wantDim, wantDim)
		}

		bytesInRes := binary.LittleEndian.Uint32(entry[8:12])
		offset := binary.LittleEndian.Uint32(entry[12:16])
		end := uint64(offset) + uint64(bytesInRes)
		if end > uint64(len(icoBytes)) {
			return fmt.Errorf("frame %d (%dpx) slice [%d:%d] out of bounds (%d)", i, sz, offset, end, len(icoBytes))
		}
		payload := icoBytes[offset:end]

		wantImg := renderIcon(sz)
		if sz < 256 {
			if !bytes.Equal(payload, encodeDIB32(wantImg)) {
				return fmt.Errorf("frame %d (%dpx) DIB bytes mismatch", i, sz)
			}
		} else {
			gotImg, err := png.Decode(bytes.NewReader(payload))
			if err != nil {
				return fmt.Errorf("frame %d (%dpx) decode PNG: %w", i, sz, err)
			}
			if gotImg.Bounds() != wantImg.Bounds() {
				return fmt.Errorf("frame %d (%dpx) bounds = %v, want %v", i, sz, gotImg.Bounds(), wantImg.Bounds())
			}
			b := wantImg.Bounds()
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					gotPx := color.NRGBAModel.Convert(gotImg.At(x, y)).(color.NRGBA)
					wantPx := wantImg.NRGBAAt(x, y)
					if gotPx != wantPx {
						return fmt.Errorf("frame %d (%dpx) pixel (%d,%d) = %+v, want %+v", i, sz, x, y, gotPx, wantPx)
					}
				}
			}
		}

		verifiedFrames = append(verifiedFrames, icoFrame{size: sz, icoData: payload})
	}

	if wantICO := encodeICO(verifiedFrames); !bytes.Equal(icoBytes, wantICO) {
		return fmt.Errorf("quickdrop.ico container bytes differ from expected layout")
	}

	wantAMD64, err := encodeResourceCOFF(coffMachineAMD64, relocAMD64Addr32NB, verifiedFrames)
	if err != nil {
		return fmt.Errorf("encode expected amd64 syso: %w", err)
	}
	if !bytes.Equal(amd64Bytes, wantAMD64) {
		return fmt.Errorf("resource_windows_amd64.syso does not match quickdrop.ico frames")
	}

	wantARM64, err := encodeResourceCOFF(coffMachineARM64, relocARM64Addr32NB, verifiedFrames)
	if err != nil {
		return fmt.Errorf("encode expected arm64 syso: %w", err)
	}
	if !bytes.Equal(arm64Bytes, wantARM64) {
		return fmt.Errorf("resource_windows_arm64.syso does not match quickdrop.ico frames")
	}

	return nil
}

func renderIcon(size int) *image.NRGBA {
	const ss = 4
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	tileTop := color.NRGBA{R: 0x24, G: 0x24, B: 0x28, A: 0xff}
	tileBot := color.NRGBA{R: 0x15, G: 0x15, B: 0x18, A: 0xff}
	rimTop := color.NRGBA{R: 0x72, G: 0x72, B: 0x78, A: 0xff}
	rimBot := color.NRGBA{R: 0x3c, G: 0x3c, B: 0x42, A: 0xff}
	dropTop := color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff}
	dropBot := color.NRGBA{R: 0xe4, G: 0xe4, B: 0xe7, A: 0xff}

	aa := 1.0 / float64(size)
	borderW := 0.028
	r1 := 0.224
	r2 := 0.024
	strokeR := 0.031
	if size <= 24 {
		borderW = 0.036
		r1 = 0.228
		r2 = 0.028
		strokeR = 0.037
	}
	const cy = 0.595
	const h = 0.39

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var rSum, gSum, bSum, aSum float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					u := (float64(x) + (float64(sx)+0.5)/ss) / float64(size)
					v := (float64(y) + (float64(sy)+0.5)/ss) / float64(size)

					dTile := sdRoundedBox(u-0.5, v-0.5, 0.455, 0.455, 0.19)
					tileCov := smoothCoverage(dTile, aa)
					if tileCov <= 0 {
						continue
					}

					tTile := math.Max(0, math.Min(1, (v-0.05)/0.90))
					r, g, b := lerpColor(float64(tileTop.R), float64(tileTop.G), float64(tileTop.B), tileBot, tTile)
					if dTile > -borderW {
						tRim := math.Max(0, math.Min(1, (v-0.05)/0.90))
						rimR, rimG, rimB := lerpColor(float64(rimTop.R), float64(rimTop.G), float64(rimTop.B), rimBot, tRim)
						borderMix := smoothCoverage(math.Abs(dTile+borderW*0.5)-borderW*0.5, aa)
						r = r*(1-borderMix) + rimR*borderMix
						g = g*(1-borderMix) + rimG*borderMix
						b = b*(1-borderMix) + rimB*borderMix
					}

					// Monochrome geometric droplet with crisp downward transfer arrow cutout.
					dDrop := sdUnevenCapsule(u-0.5, cy-v, r1, r2, h)
					dStem := sdSegment(u, v, 0.5, 0.455, 0.5, 0.675) - strokeR
					dLeft := sdSegment(u, v, 0.405, 0.585, 0.5, 0.680) - strokeR
					dRight := sdSegment(u, v, 0.595, 0.585, 0.5, 0.680) - strokeR
					dArrow := math.Min(dStem, math.Min(dLeft, dRight))
					dMark := math.Max(dDrop, -dArrow)

					if dropCov := smoothCoverage(dMark, aa); dropCov > 0 {
						tDrop := math.Max(0, math.Min(1, (v-0.20)/0.60))
						dr, dg, db := lerpColor(float64(dropTop.R), float64(dropTop.G), float64(dropTop.B), dropBot, tDrop)
						r = r*(1-dropCov) + dr*dropCov
						g = g*(1-dropCov) + dg*dropCov
						b = b*(1-dropCov) + db*dropCov
					}

					rSum += r * tileCov
					gSum += g * tileCov
					bSum += b * tileCov
					aSum += tileCov
				}
			}

			samples := float64(ss * ss)
			alpha := aSum / samples
			if alpha <= 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: clampByte(rSum / aSum),
				G: clampByte(gSum / aSum),
				B: clampByte(bSum / aSum),
				A: clampByte(alpha * 255.0),
			})
		}
	}

	return img
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	if denom == 0 {
		return math.Hypot(pax, pay)
	}
	h := math.Max(0, math.Min(1, (pax*bax+pay*bay)/denom))
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func sdRoundedBox(px, py, bx, by, radius float64) float64 {
	qx := math.Abs(px) - bx + radius
	qy := math.Abs(py) - by + radius
	out := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	in := math.Min(math.Max(qx, qy), 0)
	return out + in - radius
}

// sdUnevenCapsule computes the exact signed distance to a vertical teardrop/uneven
// capsule with lower bulb radius r1 at (0, 0) and upper tip radius r2 at (0, h).
func sdUnevenCapsule(px, py, r1, r2, h float64) float64 {
	px = math.Abs(px)
	b := (r1 - r2) / h
	a := math.Sqrt(math.Max(0, 1.0-b*b))
	k := -px*b + py*a
	if k < 0.0 {
		return math.Hypot(px, py) - r1
	}
	if k > a*h {
		return math.Hypot(px, py-h) - r2
	}
	return px*a + py*b - r1
}

func smoothCoverage(dist, aa float64) float64 {
	if aa <= 0 {
		if dist <= 0 {
			return 1
		}
		return 0
	}
	t := 0.5 - dist/aa
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t
}

func lerpColor(r, g, b float64, target color.NRGBA, t float64) (float64, float64, float64) {
	return r*(1-t) + float64(target.R)*t,
		g*(1-t) + float64(target.G)*t,
		b*(1-t) + float64(target.B)*t
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodeDIB32(img *image.NRGBA) []byte {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()

	xorBytes := w * h * 4
	andStride := ((w + 31) / 32) * 4
	andBytes := andStride * h

	out := make([]byte, 40+xorBytes+andBytes)
	binary.LittleEndian.PutUint32(out[0:4], 40)           // biSize
	binary.LittleEndian.PutUint32(out[4:8], uint32(w))    // biWidth
	binary.LittleEndian.PutUint32(out[8:12], uint32(h*2)) // biHeight (XOR + AND)
	binary.LittleEndian.PutUint16(out[12:14], 1)          // biPlanes
	binary.LittleEndian.PutUint16(out[14:16], 32)         // biBitCount
	binary.LittleEndian.PutUint32(out[20:24], uint32(xorBytes+andBytes))

	xor := out[40 : 40+xorBytes]
	andMask := out[40+xorBytes:]

	for row := 0; row < h; row++ {
		sy := b.Max.Y - 1 - row
		xorRow := row * w * 4
		andRow := row * andStride
		for col := 0; col < w; col++ {
			c := img.NRGBAAt(b.Min.X+col, sy)
			off := xorRow + col*4
			xor[off] = c.B
			xor[off+1] = c.G
			xor[off+2] = c.R
			xor[off+3] = c.A
			if c.A == 0 {
				andMask[andRow+col/8] |= 1 << (7 - uint(col%8))
			}
		}
	}

	return out
}

func encodeICO(frames []icoFrame) []byte {
	headerLen := 6 + len(frames)*16
	totalLen := headerLen
	for _, f := range frames {
		totalLen += len(f.icoData)
	}

	out := make([]byte, totalLen)
	binary.LittleEndian.PutUint16(out[0:2], 0)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint16(out[4:6], uint16(len(frames)))

	offset := headerLen
	for i, f := range frames {
		dim := uint8(f.size)
		if f.size >= 256 {
			dim = 0
		}
		entry := out[6+i*16 : 6+(i+1)*16]
		entry[0] = dim
		entry[1] = dim
		entry[2] = 0
		entry[3] = 0
		binary.LittleEndian.PutUint16(entry[4:6], 1)
		binary.LittleEndian.PutUint16(entry[6:8], 32)
		binary.LittleEndian.PutUint32(entry[8:12], uint32(len(f.icoData)))
		binary.LittleEndian.PutUint32(entry[12:16], uint32(offset))
		copy(out[offset:], f.icoData)
		offset += len(f.icoData)
	}
	return out
}

func encodeGroupIconDir(frames []icoFrame) []byte {
	out := make([]byte, 6+len(frames)*14)
	binary.LittleEndian.PutUint16(out[0:2], 0)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint16(out[4:6], uint16(len(frames)))

	for i, f := range frames {
		dim := uint8(f.size)
		if f.size >= 256 {
			dim = 0
		}
		entry := out[6+i*14 : 6+(i+1)*14]
		entry[0] = dim
		entry[1] = dim
		entry[2] = 0
		entry[3] = 0
		binary.LittleEndian.PutUint16(entry[4:6], 1)
		binary.LittleEndian.PutUint16(entry[6:8], 32)
		binary.LittleEndian.PutUint32(entry[8:12], uint32(len(f.icoData)))
		binary.LittleEndian.PutUint16(entry[12:14], uint16(i+1))
	}
	return out
}

func encodeResourceCOFF(machine, relocType uint16, frames []icoFrame) ([]byte, error) {
	if len(frames) == 0 {
		return nil, fmt.Errorf("at least one icon frame is required")
	}

	rsrc, relocOffsets := buildRSRC(frames)

	type coffReloc struct {
		virtualAddr uint32
		symIndex    uint32
		relocType   uint16
	}
	relocs := make([]coffReloc, len(relocOffsets))
	for i, off := range relocOffsets {
		relocs[i] = coffReloc{
			virtualAddr: off,
			symIndex:    0,
			relocType:   relocType,
		}
	}

	const (
		coffHeaderSize = 20
		secHeaderSize  = 40
		relocSize      = 10
		symSize        = 18
		strTabSize     = 4
	)

	ptrToRaw := uint32(coffHeaderSize + secHeaderSize)
	ptrToRelocs := ptrToRaw + uint32(len(rsrc))
	ptrToSyms := ptrToRelocs + uint32(len(relocs)*relocSize)
	totalSize := int(ptrToSyms) + symSize + strTabSize

	out := make([]byte, totalSize)

	// COFF file header.
	binary.LittleEndian.PutUint16(out[0:2], machine)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint32(out[8:12], ptrToSyms)
	binary.LittleEndian.PutUint32(out[12:16], 1)

	// .rsrc section header.
	sec := out[coffHeaderSize : coffHeaderSize+secHeaderSize]
	copy(sec[0:8], ".rsrc\x00\x00\x00")
	binary.LittleEndian.PutUint32(sec[16:20], uint32(len(rsrc)))
	binary.LittleEndian.PutUint32(sec[20:24], ptrToRaw)
	binary.LittleEndian.PutUint32(sec[24:28], ptrToRelocs)
	binary.LittleEndian.PutUint16(sec[32:34], uint16(len(relocs)))
	binary.LittleEndian.PutUint32(sec[36:40], 0x40000040)

	// .rsrc raw data.
	copy(out[ptrToRaw:], rsrc)

	// Relocations.
	for i, rel := range relocs {
		pos := int(ptrToRelocs) + i*relocSize
		binary.LittleEndian.PutUint32(out[pos:pos+4], rel.virtualAddr)
		binary.LittleEndian.PutUint32(out[pos+4:pos+8], rel.symIndex)
		binary.LittleEndian.PutUint16(out[pos+8:pos+10], rel.relocType)
	}

	// Symbol table (1 static symbol ".rsrc" in section 1).
	sym := out[ptrToSyms : ptrToSyms+symSize]
	copy(sym[0:8], ".rsrc\x00\x00\x00")
	binary.LittleEndian.PutUint16(sym[12:14], 1)
	sym[16] = 3 // IMAGE_SYM_CLASS_STATIC

	// Empty COFF string table (4-byte length = 4).
	binary.LittleEndian.PutUint32(out[ptrToSyms+symSize:], strTabSize)

	return out, nil
}

func buildRSRC(frames []icoFrame) ([]byte, []uint32) {
	const (
		dirHeaderSize = 16
		dirEntrySize  = 8
		dataEntrySize = 16
		subdirBit     = uint32(0x80000000)
	)

	n := len(frames)
	groupData := encodeGroupIconDir(frames)

	rootOff := uint32(0)
	iconTypeDirOff := rootOff + dirHeaderSize + 2*dirEntrySize
	groupTypeDirOff := iconTypeDirOff + dirHeaderSize + uint32(n)*dirEntrySize
	iconLangDirsOff := groupTypeDirOff + dirHeaderSize + 1*dirEntrySize
	groupLangDirOff := iconLangDirsOff + uint32(n)*(dirHeaderSize+dirEntrySize)
	dataEntriesOff := groupLangDirOff + (dirHeaderSize + dirEntrySize)
	payloadsOff := dataEntriesOff + uint32(n+1)*dataEntrySize

	payloadOffs := make([]uint32, n+1)
	cursor := payloadsOff
	for i, f := range frames {
		payloadOffs[i] = cursor
		cursor = align4(cursor + uint32(len(f.icoData)))
	}
	payloadOffs[n] = cursor
	cursor = align4(cursor + uint32(len(groupData)))

	rsrc := make([]byte, cursor)
	relocOffsets := make([]uint32, 0, n+1)

	writeDir := func(off uint32, idEntries uint16) {
		binary.LittleEndian.PutUint16(rsrc[off+14:off+16], idEntries)
	}
	writeEntry := func(off uint32, id, target uint32) {
		binary.LittleEndian.PutUint32(rsrc[off:off+4], id)
		binary.LittleEndian.PutUint32(rsrc[off+4:off+8], target)
	}
	writeDataEntry := func(off uint32, dataOff, size uint32) {
		binary.LittleEndian.PutUint32(rsrc[off:off+4], dataOff)
		binary.LittleEndian.PutUint32(rsrc[off+4:off+8], size)
		relocOffsets = append(relocOffsets, off)
	}

	// Level 1: root (RT_ICON=3, RT_GROUP_ICON=14 in ascending ID order).
	writeDir(rootOff, 2)
	writeEntry(rootOff+dirHeaderSize, rtIcon, subdirBit|iconTypeDirOff)
	writeEntry(rootOff+dirHeaderSize+dirEntrySize, rtGroupIcon, subdirBit|groupTypeDirOff)

	// Level 2: RT_ICON entries (IDs 1..N).
	writeDir(iconTypeDirOff, uint16(n))
	for i := 0; i < n; i++ {
		langOff := iconLangDirsOff + uint32(i)*(dirHeaderSize+dirEntrySize)
		writeEntry(iconTypeDirOff+dirHeaderSize+uint32(i)*dirEntrySize, uint32(i+1), subdirBit|langOff)

		dataOff := dataEntriesOff + uint32(i)*dataEntrySize
		writeDir(langOff, 1)
		writeEntry(langOff+dirHeaderSize, langENUS, dataOff)

		writeDataEntry(dataOff, payloadOffs[i], uint32(len(frames[i].icoData)))
		copy(rsrc[payloadOffs[i]:], frames[i].icoData)
	}

	// Level 2: RT_GROUP_ICON entry (ID 1).
	writeDir(groupTypeDirOff, 1)
	writeEntry(groupTypeDirOff+dirHeaderSize, 1, subdirBit|groupLangDirOff)

	groupDataEntryOff := dataEntriesOff + uint32(n)*dataEntrySize
	writeDir(groupLangDirOff, 1)
	writeEntry(groupLangDirOff+dirHeaderSize, langENUS, groupDataEntryOff)

	writeDataEntry(groupDataEntryOff, payloadOffs[n], uint32(len(groupData)))
	copy(rsrc[payloadOffs[n]:], groupData)

	return rsrc, relocOffsets
}

func align4(v uint32) uint32 {
	return (v + 3) &^ 3
}
