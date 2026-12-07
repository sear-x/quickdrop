// Package window hosts the native QuickDrop desktop window.
package window

import "context"

// Options configures the QuickDrop desktop window.
type Options struct {
	Title     string
	URL       string
	DataPath  string
	Width     int
	Height    int
	MinWidth  int
	MinHeight int
	IconID    uint
	Debug     bool
}

// Run opens the desktop window and blocks until the user closes it or ctx is canceled.
func Run(ctx context.Context, opts Options) error {
	return runPlatform(ctx, opts)
}

// ShowError displays a native error dialog when running in desktop GUI mode.
func ShowError(title, message string) {
	showErrorPlatform(title, message)
}
