//go:build windows

package window

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	defaultWidth     = 680
	defaultHeight    = 400
	defaultMinWidth  = 600
	defaultMinHeight = 360

	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3)

	dwmwaUseImmersiveDarkMode   = 20
	dwmwaUseImmersiveDarkModeV1 = 19

	mbOK        = 0x00000000
	mbIconError = 0x00000010
)

var (
	user32                        = windows.NewLazySystemDLL("user32.dll")
	procSetProcessDpiAwarenessCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	procMessageBoxW               = user32.NewProc("MessageBoxW")
	dwmapi                        = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttribute     = dwmapi.NewProc("DwmSetWindowAttribute")
)

func runPlatform(ctx context.Context, opts Options) error {
	if opts.URL == "" {
		return errors.New("window URL cannot be empty")
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	enableDPIAwareness()

	title := opts.Title
	if title == "" {
		title = "QuickDrop"
	}
	width := opts.Width
	if width <= 0 {
		width = defaultWidth
	}
	height := opts.Height
	if height <= 0 {
		height = defaultHeight
	}
	minW := opts.MinWidth
	if minW <= 0 {
		minW = defaultMinWidth
	}
	minH := opts.MinHeight
	if minH <= 0 {
		minH = defaultMinHeight
	}

	dataPath := opts.DataPath
	if dataPath == "" {
		if cacheDir, err := os.UserCacheDir(); err == nil {
			dataPath = filepath.Join(cacheDir, "QuickDrop", "WebView2")
		}
	}
	if dataPath != "" {
		_ = os.MkdirAll(dataPath, 0o755)
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     opts.Debug,
		DataPath:  dataPath,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  title,
			Width:  uint(width),
			Height: uint(height),
			Center: true,
		},
	})
	if w == nil {
		return errors.New("could not initialize Microsoft Edge WebView2 Runtime")
	}
	defer w.Destroy()

	w.SetSize(minW, minH, webview2.HintMin)
	if isWindowsDarkTheme() {
		applyDarkTitleBar(uintptr(w.Window()))
	}

	doneCh := make(chan struct{})
	defer close(doneCh)

	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				w.Dispatch(func() {
					w.Terminate()
				})
			case <-doneCh:
			}
		}()
	}

	w.Navigate(opts.URL)
	w.Run()
	return nil
}

func showErrorPlatform(title, message string) {
	if title == "" {
		title = "QuickDrop"
	}
	titlePtr, _ := windows.UTF16PtrFromString(title)
	msgPtr, _ := windows.UTF16PtrFromString(message)
	_, _, _ = procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(msgPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		mbOK|mbIconError,
	)
}

func enableDPIAwareness() {
	if err := procSetProcessDpiAwarenessCtx.Find(); err != nil {
		return
	}
	_, _, _ = procSetProcessDpiAwarenessCtx.Call(dpiAwarenessContextPerMonitorAwareV2)
}

func isWindowsDarkTheme() bool {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return false
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false
	}
	return val == 0
}

func applyDarkTitleBar(hwnd uintptr) {
	if hwnd == 0 || procDwmSetWindowAttribute.Find() != nil {
		return
	}
	var dark int32 = 1
	r, _, _ := procDwmSetWindowAttribute.Call(
		hwnd,
		dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&dark)),
		unsafe.Sizeof(dark),
	)
	if r != 0 {
		_, _, _ = procDwmSetWindowAttribute.Call(
			hwnd,
			dwmwaUseImmersiveDarkModeV1,
			uintptr(unsafe.Pointer(&dark)),
			unsafe.Sizeof(dark),
		)
	}
}
