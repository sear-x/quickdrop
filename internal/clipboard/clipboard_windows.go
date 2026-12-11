//go:build windows

package clipboard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfUnicodeText = 13
	cfDIB         = 8
	cfHDrop       = 15
	gmemMoveable  = 0x0002

	clipboardOpenRetries = 8
	clipboardRetryDelay  = 15 * time.Millisecond
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procOpenClipboard       = user32.NewProc("OpenClipboard")
	procCloseClipboard      = user32.NewProc("CloseClipboard")
	procEmptyClipboard      = user32.NewProc("EmptyClipboard")
	procSetClipboardData    = user32.NewProc("SetClipboardData")
	procRegisterClipboardFm = user32.NewProc("RegisterClipboardFormatW")

	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalAlloc   = kernel32.NewProc("GlobalAlloc")
	procGlobalFree    = kernel32.NewProc("GlobalFree")
	procGlobalLock    = kernel32.NewProc("GlobalLock")
	procGlobalUnlock  = kernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory = kernel32.NewProc("RtlMoveMemory")
)

var clipboardMu sync.Mutex

type windowsCopier struct{}

// NewSystemCopier returns the Windows clipboard Copier implementation.
func NewSystemCopier() Copier {
	return &windowsCopier{}
}

func (c *windowsCopier) CopyText(text string) error {
	normalized := NormalizeWindowsNewlines(text)
	u16 := utf16.Encode([]rune(normalized))
	u16 = append(u16, 0)

	raw := unsafe.Slice((*byte)(unsafe.Pointer(&u16[0])), len(u16)*2)
	hMem, err := allocGlobal(raw)
	if err != nil {
		return err
	}

	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboardWithRetry(); err != nil {
		globalFree(hMem)
		return err
	}
	defer procCloseClipboard.Call()

	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		globalFree(hMem)
		return fmt.Errorf("EmptyClipboard: %w", err)
	}

	if r, _, err := procSetClipboardData.Call(cfUnicodeText, hMem); r == 0 {
		globalFree(hMem)
		return fmt.Errorf("SetClipboardData(CF_UNICODETEXT): %w", err)
	}
	return nil
}

func (c *windowsCopier) CopyImageFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	img, err := DecodeAndOrientImage(f)
	if err != nil {
		return err
	}

	dibBytes, err := EncodeDIB24(img)
	if err != nil {
		return err
	}
	pngBytes, err := EncodePNG(img)
	if err != nil {
		return err
	}

	hDIB, err := allocGlobal(dibBytes)
	if err != nil {
		return err
	}
	hPNG, err := allocGlobal(pngBytes)
	if err != nil {
		globalFree(hDIB)
		return err
	}

	pngFormat, err := registerPNGFormat()
	if err != nil {
		globalFree(hDIB)
		globalFree(hPNG)
		return err
	}

	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboardWithRetry(); err != nil {
		globalFree(hDIB)
		globalFree(hPNG)
		return err
	}
	defer procCloseClipboard.Call()

	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		globalFree(hDIB)
		globalFree(hPNG)
		return fmt.Errorf("EmptyClipboard: %w", err)
	}

	if r, _, err := procSetClipboardData.Call(cfDIB, hDIB); r == 0 {
		globalFree(hDIB)
		globalFree(hPNG)
		return fmt.Errorf("SetClipboardData(CF_DIB): %w", err)
	}

	// Once CF_DIB succeeds, Windows owns hDIB; only free hPNG if setting PNG fails.
	if r, _, _ := procSetClipboardData.Call(uintptr(pngFormat), hPNG); r == 0 {
		globalFree(hPNG)
	}

	return nil
}

func (c *windowsCopier) CopyFile(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("cannot copy directory as a single file")
	}

	raw, err := EncodeDropFiles([]string{abs})
	if err != nil {
		return err
	}
	hMem, err := allocGlobal(raw)
	if err != nil {
		return err
	}

	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboardWithRetry(); err != nil {
		globalFree(hMem)
		return err
	}
	defer procCloseClipboard.Call()

	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		globalFree(hMem)
		return fmt.Errorf("EmptyClipboard: %w", err)
	}

	if r, _, err := procSetClipboardData.Call(cfHDrop, hMem); r == 0 {
		globalFree(hMem)
		return fmt.Errorf("SetClipboardData(CF_HDROP): %w", err)
	}
	return nil
}

func openClipboardWithRetry() error {
	var lastErr error
	for i := 0; i < clipboardOpenRetries; i++ {
		r, _, err := procOpenClipboard.Call(0)
		if r != 0 {
			return nil
		}
		lastErr = err
		time.Sleep(clipboardRetryDelay)
	}
	if lastErr == nil {
		lastErr = errors.New("clipboard is busy")
	}
	return fmt.Errorf("OpenClipboard: %w", lastErr)
}

func registerPNGFormat() (uint32, error) {
	namePtr, err := windows.UTF16PtrFromString("PNG")
	if err != nil {
		return 0, err
	}
	r, _, callErr := procRegisterClipboardFm.Call(uintptr(unsafe.Pointer(namePtr)))
	if r == 0 {
		return 0, fmt.Errorf("RegisterClipboardFormatW(PNG): %w", callErr)
	}
	return uint32(r), nil
}

func allocGlobal(data []byte) (uintptr, error) {
	if len(data) == 0 {
		return 0, errors.New("cannot allocate zero-length clipboard buffer")
	}
	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if hMem == 0 {
		return 0, fmt.Errorf("GlobalAlloc: %w", err)
	}
	ptr, _, lockErr := procGlobalLock.Call(hMem)
	if ptr == 0 {
		globalFree(hMem)
		return 0, fmt.Errorf("GlobalLock: %w", lockErr)
	}
	_, _, _ = procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	_, _, _ = procGlobalUnlock.Call(hMem)
	return hMem, nil
}

func globalFree(hMem uintptr) {
	if hMem != 0 {
		_, _, _ = procGlobalFree.Call(hMem)
	}
}
