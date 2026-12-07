package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func buildTestFrames() []icoFrame {
	frames := make([]icoFrame, 0, len(iconSizes))
	for _, sz := range iconSizes {
		img := renderIcon(sz)
		if sz >= 256 {
			b, err := encodePNG(img)
			if err != nil {
				panic(err)
			}
			frames = append(frames, icoFrame{size: sz, icoData: b})
		} else {
			frames = append(frames, icoFrame{size: sz, icoData: encodeDIB32(img)})
		}
	}
	return frames
}

func TestEncodeICOFormat(t *testing.T) {
	frames := buildTestFrames()
	ico := encodeICO(frames)

	if len(ico) < 6+len(frames)*16 {
		t.Fatalf("ico too small: %d bytes", len(ico))
	}
	if binary.LittleEndian.Uint16(ico[0:2]) != 0 || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		t.Fatalf("unexpected ICONDIR header: %v", ico[0:4])
	}
	if count := binary.LittleEndian.Uint16(ico[4:6]); int(count) != len(frames) {
		t.Fatalf("entry count = %d, want %d", count, len(frames))
	}

	pngMagic := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	for i, f := range frames {
		entry := ico[6+i*16 : 6+(i+1)*16]
		bytesInRes := binary.LittleEndian.Uint32(entry[8:12])
		offset := binary.LittleEndian.Uint32(entry[12:16])
		payload := ico[offset : offset+bytesInRes]

		if f.size >= 256 {
			if entry[0] != 0 || entry[1] != 0 {
				t.Fatalf("256px frame dimensions = (%d,%d), want (0,0)", entry[0], entry[1])
			}
			if !bytes.HasPrefix(payload, pngMagic) {
				t.Fatalf("256px frame missing PNG magic")
			}
			continue
		}

		if int(entry[0]) != f.size || int(entry[1]) != f.size {
			t.Fatalf("frame %d dimensions = (%d,%d), want (%d,%d)", i, entry[0], entry[1], f.size, f.size)
		}
		biSize := binary.LittleEndian.Uint32(payload[0:4])
		biHeight := binary.LittleEndian.Uint32(payload[8:12])
		if biSize != 40 || int(biHeight) != f.size*2 {
			t.Fatalf("frame %d DIB header biSize=%d biHeight=%d", i, biSize, biHeight)
		}
	}
}

func absDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestRenderIconMonochromeDroplet(t *testing.T) {
	for _, sz := range iconSizes {
		img := renderIcon(sz)
		b := img.Bounds()
		if b.Dx() != sz || b.Dy() != sz {
			t.Fatalf("size %d bounds = %v", sz, b)
		}

		// Outer rounded corner must be transparent.
		if corner := img.NRGBAAt(0, 0); corner.A != 0 {
			t.Fatalf("size %d corner (0,0) alpha = %d, want 0", sz, corner.A)
		}

		// Droplet flank must be bright neutral alabaster.
		flank := img.NRGBAAt(int(float64(sz)*0.33), int(float64(sz)*0.64))
		minFlank := uint8(200)
		if sz == 16 {
			minFlank = 175
		}
		if flank.A != 255 || flank.R < minFlank || flank.G < minFlank || flank.B < minFlank {
			t.Fatalf("size %d droplet flank = %+v, want bright opaque alabaster", sz, flank)
		}

		// Downward transfer arrow cue carved at center of droplet must be dark.
		center := img.NRGBAAt(sz/2, int(float64(sz)*0.60))
		if sz >= 24 {
			if center.A != 255 || center.R >= 100 || center.G >= 100 || center.B >= 100 {
				t.Fatalf("size %d arrow cutout center = %+v, want dark carved cue", sz, center)
			}
		} else if center.A != 255 || int(center.R)+40 >= int(flank.R) {
			t.Fatalf("size %d arrow cutout center = %+v not distinct from flank = %+v", sz, center, flank)
		}

		// Tile background must be dark neutral graphite.
		tileBg := img.NRGBAAt(int(float64(sz)*0.18), int(float64(sz)*0.18))
		if tileBg.A != 255 || tileBg.R > 55 || tileBg.G > 55 || tileBg.B > 55 {
			t.Fatalf("size %d tile background = %+v, want dark opaque graphite", sz, tileBg)
		}

		// All visible pixels must stay monochrome (zero blue accent pixels).
		for y := 0; y < sz; y++ {
			for x := 0; x < sz; x++ {
				px := img.NRGBAAt(x, y)
				if px.A <= 16 {
					continue
				}
				if absDiffU8(px.R, px.G) > 8 || absDiffU8(px.G, px.B) > 8 || absDiffU8(px.B, px.R) > 8 {
					t.Fatalf("size %d pixel (%d,%d) not monochrome: %+v", sz, x, y, px)
				}
			}
		}
	}

	// Verify horizontal symmetry and vertical teardrop taper on 64x64 frame.
	img64 := renderIcon(64)
	for y := 0; y < 64; y++ {
		for x := 0; x < 32; x++ {
			l := img64.NRGBAAt(x, y)
			r := img64.NRGBAAt(63-x, y)
			if absDiffU8(l.R, r.R) > 3 || absDiffU8(l.G, r.G) > 3 || absDiffU8(l.B, r.B) > 3 || absDiffU8(l.A, r.A) > 3 {
				t.Fatalf("64px asymmetry at (%d,%d): left=%+v right=%+v", x, y, l, r)
			}
		}
	}

	// Verify top rim highlight pops relative to dark tile interior on 64x64 frame.
	rimTopPx := img64.NRGBAAt(32, 3)
	tileInteriorPx := img64.NRGBAAt(12, 12)
	if int(rimTopPx.R) < int(tileInteriorPx.R)+35 {
		t.Fatalf("expected top rim highlight (%+v) brighter than tile interior (%+v)", rimTopPx, tileInteriorPx)
	}

	countBright := func(y int) int {
		n := 0
		for x := 0; x < 64; x++ {
			if img64.NRGBAAt(x, y).R >= 200 {
				n++
			}
		}
		return n
	}
	tipWidth := countBright(16)
	bulbWidth := countBright(40)
	if tipWidth == 0 || bulbWidth <= tipWidth*2 {
		t.Fatalf("expected teardrop taper (tipWidth=%d, bulbWidth=%d)", tipWidth, bulbWidth)
	}
}

func TestEncodeResourceCOFF(t *testing.T) {
	frames := buildTestFrames()
	for _, tc := range []struct {
		name      string
		machine   uint16
		relocType uint16
	}{
		{"amd64", coffMachineAMD64, relocAMD64Addr32NB},
		{"arm64", coffMachineARM64, relocARM64Addr32NB},
	} {
		t.Run(tc.name, func(t *testing.T) {
			syso, err := encodeResourceCOFF(tc.machine, tc.relocType, frames)
			if err != nil {
				t.Fatalf("encodeResourceCOFF: %v", err)
			}
			if got := binary.LittleEndian.Uint16(syso[0:2]); got != tc.machine {
				t.Fatalf("Machine = 0x%x, want 0x%x", got, tc.machine)
			}
			if got := binary.LittleEndian.Uint16(syso[2:4]); got != 1 {
				t.Fatalf("NumberOfSections = %d, want 1", got)
			}
			if got := binary.LittleEndian.Uint32(syso[12:16]); got != 1 {
				t.Fatalf("NumberOfSymbols = %d, want 1", got)
			}

			sec := syso[20:60]
			if string(sec[0:5]) != ".rsrc" {
				t.Fatalf("section name = %q, want .rsrc", string(sec[0:8]))
			}
			sizeOfRaw := binary.LittleEndian.Uint32(sec[16:20])
			if sizeOfRaw%4 != 0 {
				t.Fatalf(".rsrc sizeOfRaw = %d, want 4-byte aligned", sizeOfRaw)
			}
			ptrToRelocs := binary.LittleEndian.Uint32(sec[24:28])
			numRelocs := binary.LittleEndian.Uint16(sec[32:34])
			wantRelocs := uint16(len(frames) + 1)
			if numRelocs != wantRelocs {
				t.Fatalf("NumberOfRelocations = %d, want %d", numRelocs, wantRelocs)
			}

			for i := 0; i < int(numRelocs); i++ {
				pos := int(ptrToRelocs) + i*10
				va := binary.LittleEndian.Uint32(syso[pos : pos+4])
				rType := binary.LittleEndian.Uint16(syso[pos+8 : pos+10])
				if va == 0 || va >= sizeOfRaw {
					t.Fatalf("reloc %d VirtualAddress = %d out of range [1,%d)", i, va, sizeOfRaw)
				}
				if rType != tc.relocType {
					t.Fatalf("reloc %d Type = 0x%x, want 0x%x", i, rType, tc.relocType)
				}
			}
		})
	}
}

func TestVerifyArtifacts(t *testing.T) {
	if err := verifyArtifacts(filepath.Join("..", "..")); err != nil {
		t.Fatalf("verify committed repo artifacts: %v", err)
	}

	tmpDir := t.TempDir()
	frames := buildTestFrames()
	icoBytes := encodeICO(frames)
	amd64Bytes, err := encodeResourceCOFF(coffMachineAMD64, relocAMD64Addr32NB, frames)
	if err != nil {
		t.Fatalf("encodeResourceCOFF amd64: %v", err)
	}
	arm64Bytes, err := encodeResourceCOFF(coffMachineARM64, relocARM64Addr32NB, frames)
	if err != nil {
		t.Fatalf("encodeResourceCOFF arm64: %v", err)
	}

	icoPath := filepath.Join(tmpDir, "assets", "icon", "quickdrop.ico")
	amd64Path := filepath.Join(tmpDir, "cmd", "quickdrop", "resource_windows_amd64.syso")
	arm64Path := filepath.Join(tmpDir, "cmd", "quickdrop", "resource_windows_arm64.syso")

	if err := writeArtifact(icoPath, icoBytes); err != nil {
		t.Fatalf("write temp ico: %v", err)
	}
	if err := writeArtifact(amd64Path, amd64Bytes); err != nil {
		t.Fatalf("write temp amd64 syso: %v", err)
	}
	if err := writeArtifact(arm64Path, arm64Bytes); err != nil {
		t.Fatalf("write temp arm64 syso: %v", err)
	}

	if err := verifyArtifacts(tmpDir); err != nil {
		t.Fatalf("verifyArtifacts(tmpDir) unexpected error: %v", err)
	}

	// Tampering with .syso bytes must fail verification.
	corruptedAMD64 := append([]byte(nil), amd64Bytes...)
	corruptedAMD64[len(corruptedAMD64)-1] ^= 0xff
	if err := os.WriteFile(amd64Path, corruptedAMD64, 0o644); err != nil {
		t.Fatalf("write corrupted amd64 syso: %v", err)
	}
	if err := verifyArtifacts(tmpDir); err == nil {
		t.Fatalf("expected error for corrupted amd64 syso, got nil")
	}

	// Restore amd64.syso, then tamper with 1 pixel of the 256px PNG frame across all artifacts.
	if err := os.WriteFile(amd64Path, amd64Bytes, 0o644); err != nil {
		t.Fatalf("restore amd64 syso: %v", err)
	}
	tamperedFrames := append([]icoFrame(nil), frames...)
	img256 := renderIcon(256)
	px := img256.NRGBAAt(128, 128)
	px.R ^= 0x01
	img256.SetNRGBA(128, 128, px)
	tamperedPNG, err := encodePNG(img256)
	if err != nil {
		t.Fatalf("encode tampered PNG: %v", err)
	}
	tamperedFrames[len(tamperedFrames)-1] = icoFrame{size: 256, icoData: tamperedPNG}

	tamperedICO := encodeICO(tamperedFrames)
	tamperedAMD64, err := encodeResourceCOFF(coffMachineAMD64, relocAMD64Addr32NB, tamperedFrames)
	if err != nil {
		t.Fatalf("encode tampered amd64 syso: %v", err)
	}
	tamperedARM64, err := encodeResourceCOFF(coffMachineARM64, relocARM64Addr32NB, tamperedFrames)
	if err != nil {
		t.Fatalf("encode tampered arm64 syso: %v", err)
	}
	if err := os.WriteFile(icoPath, tamperedICO, 0o644); err != nil {
		t.Fatalf("write tampered ico: %v", err)
	}
	if err := os.WriteFile(amd64Path, tamperedAMD64, 0o644); err != nil {
		t.Fatalf("write tampered amd64 syso: %v", err)
	}
	if err := os.WriteFile(arm64Path, tamperedARM64, 0o644); err != nil {
		t.Fatalf("write tampered arm64 syso: %v", err)
	}

	if err := verifyArtifacts(tmpDir); err == nil {
		t.Fatalf("expected error for 1-pixel-modified 256px PNG frame, got nil")
	}
}
