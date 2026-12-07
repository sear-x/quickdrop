//go:build windows

package shell

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

type windowsOpener struct{}

// NewSystemOpener returns the Windows Explorer Opener implementation.
func NewSystemOpener() Opener {
	return &windowsOpener{}
}

func (o *windowsOpener) OpenFolder(dir string) error {
	abs, err := sanitizePath(dir)
	if err != nil {
		return err
	}
	return launchExplorer(formatOpenFolderCmdLine(abs))
}

func formatOpenFolderCmdLine(abs string) string {
	if strings.HasSuffix(abs, `\`) {
		if !strings.ContainsAny(abs, " \t") {
			return fmt.Sprintf("explorer.exe %s", abs)
		}
		trimmed := strings.TrimRight(abs, `\`)
		if trimmed != "" && !strings.HasSuffix(trimmed, ":") {
			return fmt.Sprintf(`explorer.exe "%s"`, trimmed)
		}
		return fmt.Sprintf("explorer.exe %s", abs)
	}
	return fmt.Sprintf(`explorer.exe "%s"`, abs)
}

func (o *windowsOpener) RevealFile(path, fallbackDir string) error {
	if strings.TrimSpace(path) != "" {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			abs, err := sanitizePath(path)
			if err != nil {
				return err
			}
			return launchExplorer(fmt.Sprintf(`explorer.exe /select,"%s"`, abs))
		}
	}
	return o.OpenFolder(fallbackDir)
}

func sanitizePath(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", errors.New("path cannot be empty")
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", err
	}
	if strings.ContainsAny(abs, "\"\r\n") {
		return "", errors.New("path contains unsupported characters")
	}
	return abs, nil
}

func launchExplorer(cmdLine string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: cmdLine,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}
