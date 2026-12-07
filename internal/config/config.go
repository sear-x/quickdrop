// Package config loads and initializes QuickDrop's lightweight JSON configuration.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sear-x/quickdrop/internal/token"
)

// DefaultPort is the default TCP port for the QuickDrop LAN server.
const DefaultPort = 8787

// Config holds user-configurable QuickDrop settings.
type Config struct {
	SaveDir   string `json:"saveDir"`
	Port      int    `json:"port"`
	AutoCopy  bool   `json:"autoCopy"`
	PairToken string `json:"pairToken,omitempty"`
}

// Default returns the default QuickDrop configuration.
func Default() Config {
	return Config{
		SaveDir:  "",
		Port:     DefaultPort,
		AutoCopy: false,
	}
}

// DefaultPath returns the per-user default config file path (%APPDATA%\QuickDrop\config.json on Windows).
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "QuickDrop", "config.json"), nil
}

// Load reads a JSON config file from path. If optional is true and the file does not exist,
// Default() is returned without error.
func Load(path string, optional bool) (Config, error) {
	cfg := Default()
	cleanedPath := strings.TrimSpace(path)
	if cleanedPath == "" {
		if optional {
			return cfg, nil
		}
		return Config{}, errors.New("config path cannot be empty")
	}

	raw, err := os.ReadFile(cleanedPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && optional {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config %q: %w", cleanedPath, err)
	}

	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &cfg); err != nil {
			return Config{}, fmt.Errorf("parse config %q: %w", cleanedPath, err)
		}
	}

	if cfg.Port == 0 {
		cfg.Port = DefaultPort
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("invalid port %d in config %q: must be between 1 and 65535", cfg.Port, cleanedPath)
	}

	if expanded, err := expandSaveDir(cfg.SaveDir); err != nil {
		return Config{}, fmt.Errorf("resolve saveDir in config %q: %w", cleanedPath, err)
	} else {
		cfg.SaveDir = expanded
	}
	cfg.PairToken = strings.TrimSpace(cfg.PairToken)

	return cfg, nil
}

// SavePairToken atomically persists pairToken to path while preserving existing settings verbatim.
func SavePairToken(path, pairToken string) error {
	cleanedPath := strings.TrimSpace(path)
	if cleanedPath == "" {
		return errors.New("config path cannot be empty")
	}
	cleanedToken := strings.TrimSpace(pairToken)
	if !token.Valid(cleanedToken) {
		return errors.New("invalid pair token")
	}

	dir := filepath.Dir(cleanedPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	diskCfg := Default()
	raw, err := os.ReadFile(cleanedPath)
	if err == nil {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
		if len(trimmed) > 0 {
			if err := json.Unmarshal(trimmed, &diskCfg); err != nil {
				return fmt.Errorf("parse config %q: %w", cleanedPath, err)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read config %q: %w", cleanedPath, err)
	}

	if diskCfg.Port == 0 {
		diskCfg.Port = DefaultPort
	}
	diskCfg.PairToken = cleanedToken

	data, err := json.MarshalIndent(diskCfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanupTmp := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanupTmp()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, cleanedPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// EnsurePairToken returns a valid PairToken from cfg or generates and persists a new one.
func EnsurePairToken(path string, cfg *Config) (string, error) {
	if cfg == nil {
		return "", errors.New("config cannot be nil")
	}
	if token.Valid(cfg.PairToken) {
		return cfg.PairToken, nil
	}

	newTok, err := token.Generate()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(path) != "" {
		if err := SavePairToken(path, newTok); err != nil {
			return "", err
		}
	}
	cfg.PairToken = newTok
	return newTok, nil
}

// EnsureDefaultFile writes Default() to path if the file does not already exist.
func EnsureDefaultFile(path string) error {
	cleanedPath := strings.TrimSpace(path)
	if cleanedPath == "" {
		return errors.New("config path cannot be empty")
	}
	if err := os.MkdirAll(filepath.Dir(cleanedPath), 0o755); err != nil {
		return err
	}

	f, err := os.OpenFile(cleanedPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		return err
	}

	data, marshalErr := json.MarshalIndent(Default(), "", "  ")
	if marshalErr != nil {
		_ = f.Close()
		_ = os.Remove(cleanedPath)
		return marshalErr
	}
	data = append(data, '\n')

	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(cleanedPath)
		return writeErr
	}
	if closeErr != nil {
		_ = os.Remove(cleanedPath)
		return closeErr
	}
	return nil
}

func expandSaveDir(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if trimmed == "~" {
			return filepath.Clean(home), nil
		}
		return filepath.Clean(filepath.Join(home, trimmed[2:])), nil
	}
	return filepath.Clean(trimmed), nil
}
