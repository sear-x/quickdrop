//go:build !windows

package window

import (
	"context"
	"errors"
	"fmt"
	"os"
)

func runPlatform(context.Context, Options) error {
	return errors.New("desktop WebView2 window is only supported on Windows; run with -headless")
}

func showErrorPlatform(title, message string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)
}
