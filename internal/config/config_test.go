package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sear-x/quickdrop/internal/token"
)

func TestLoadOptionalMissingReturnsDefaults(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")

	cfg, err := Load(missing, true)
	if err != nil {
		t.Fatalf("Load optional missing returned error: %v", err)
	}
	if cfg != Default() {
		t.Fatalf("got %+v, want %+v", cfg, Default())
	}

	if _, err := Load(missing, false); err == nil {
		t.Fatal("Load required missing succeeded, want error")
	}
}

func TestLoadValidAndPartialConfig(t *testing.T) {
	dir := t.TempDir()

	customPath := filepath.Join(dir, "custom.json")
	if err := os.WriteFile(customPath, []byte(`{
  "saveDir": "D:/Photos/Drops",
  "port": 9090,
  "autoCopy": true
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(customPath, false)
	if err != nil {
		t.Fatalf("Load custom: %v", err)
	}
	if cfg.Port != 9090 || !cfg.AutoCopy || cfg.SaveDir != filepath.Clean("D:/Photos/Drops") {
		t.Fatalf("unexpected custom config: %+v", cfg)
	}

	partialPath := filepath.Join(dir, "partial.json")
	if err := os.WriteFile(partialPath, []byte(`{"autoCopy": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	partial, err := Load(partialPath, false)
	if err != nil {
		t.Fatalf("Load partial: %v", err)
	}
	if partial.Port != DefaultPort || !partial.AutoCopy || partial.SaveDir != "" {
		t.Fatalf("unexpected partial config: %+v", partial)
	}

	emptyPath := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(emptyPath, []byte("   \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	emptyCfg, err := Load(emptyPath, false)
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if emptyCfg != Default() {
		t.Fatalf("unexpected empty config: %+v", emptyCfg)
	}

	bomPath := filepath.Join(dir, "bom.json")
	bomPayload := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"port": 8888, "autoCopy": true}`)...)
	if err := os.WriteFile(bomPath, bomPayload, 0o644); err != nil {
		t.Fatal(err)
	}
	bomCfg, err := Load(bomPath, false)
	if err != nil {
		t.Fatalf("Load BOM config: %v", err)
	}
	if bomCfg.Port != 8888 || !bomCfg.AutoCopy {
		t.Fatalf("unexpected BOM config: %+v", bomCfg)
	}
}

func TestLoadTildeExpansion(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("UserHomeDir unavailable: %v", err)
	}

	p := filepath.Join(t.TempDir(), "tilde.json")
	if err := os.WriteFile(p, []byte(`{"saveDir": "~/Pictures/QuickDrop"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(p, false)
	if err != nil {
		t.Fatalf("Load tilde: %v", err)
	}
	want := filepath.Join(home, "Pictures", "QuickDrop")
	if cfg.SaveDir != want {
		t.Fatalf("SaveDir = %q, want %q", cfg.SaveDir, want)
	}
}

func TestLoadValidationErrors(t *testing.T) {
	dir := t.TempDir()

	badJSON := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(badJSON, []byte(`{"port": `), 0o644)
	if _, err := Load(badJSON, true); err == nil || !strings.Contains(err.Error(), "bad.json") {
		t.Fatalf("expected parse error mentioning config file, got %v", err)
	}

	for _, rawPort := range []string{"-1", "70000"} {
		badPort := filepath.Join(dir, "port-"+rawPort+".json")
		_ = os.WriteFile(badPort, []byte(`{"port": `+rawPort+`}`), 0o644)
		if _, err := Load(badPort, false); err == nil {
			t.Fatalf("expected port validation error for %s", rawPort)
		}
	}
}

func TestEnsureDefaultFileDoesNotOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "QuickDrop", "config.json")
	if err := EnsureDefaultFile(p); err != nil {
		t.Fatalf("EnsureDefaultFile create: %v", err)
	}

	cfg, err := Load(p, false)
	if err != nil {
		t.Fatalf("Load created default: %v", err)
	}
	if cfg != Default() {
		t.Fatalf("created config = %+v, want %+v", cfg, Default())
	}

	custom := []byte("{\"port\": 9123}\n")
	if err := os.WriteFile(p, custom, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDefaultFile(p); err != nil {
		t.Fatalf("EnsureDefaultFile second call: %v", err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(custom) {
		t.Fatalf("EnsureDefaultFile overwrote custom file: got %q", string(got))
	}
}

func TestLoadPairToken(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pair.json")
	if err := os.WriteFile(p, []byte(`{"pairToken": "  valid-pair-token-1234  "}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p, false)
	if err != nil {
		t.Fatalf("Load pairToken: %v", err)
	}
	if cfg.PairToken != "valid-pair-token-1234" {
		t.Fatalf("PairToken = %q, want %q", cfg.PairToken, "valid-pair-token-1234")
	}
}

func TestSavePairTokenCreatesUpdatesAndPreservesRawSaveDir(t *testing.T) {
	dir := t.TempDir()

	// 1. Creates new file when missing.
	newPath := filepath.Join(dir, "sub", "config.json")
	if err := SavePairToken(newPath, "first-pair-token-001"); err != nil {
		t.Fatalf("SavePairToken create: %v", err)
	}
	loadedNew, err := Load(newPath, false)
	if err != nil {
		t.Fatalf("Load created config: %v", err)
	}
	if loadedNew.Port != DefaultPort || loadedNew.PairToken != "first-pair-token-001" {
		t.Fatalf("unexpected created config: %+v", loadedNew)
	}

	// 2. Updates existing file while preserving raw ~/... saveDir, port, and autoCopy.
	existingPath := filepath.Join(dir, "existing.json")
	if err := os.WriteFile(existingPath, []byte(`{
  "saveDir": "~/Pictures/QuickDrop",
  "port": 9090,
  "autoCopy": true
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SavePairToken(existingPath, "second-pair-token-02"); err != nil {
		t.Fatalf("SavePairToken update: %v", err)
	}

	rawBytes, err := os.ReadFile(existingPath)
	if err != nil {
		t.Fatal(err)
	}
	var rawCfg Config
	if err := json.Unmarshal(rawBytes, &rawCfg); err != nil {
		t.Fatalf("unmarshal updated config: %v", err)
	}
	if rawCfg.SaveDir != "~/Pictures/QuickDrop" || rawCfg.Port != 9090 || !rawCfg.AutoCopy || rawCfg.PairToken != "second-pair-token-02" {
		t.Fatalf("unexpected raw config after SavePairToken: %+v", rawCfg)
	}

	// 3. Rotates pairToken cleanly without leaving temp files.
	if err := SavePairToken(existingPath, "third-pair-token-003"); err != nil {
		t.Fatalf("SavePairToken rotate: %v", err)
	}
	rotatedCfg, err := Load(existingPath, false)
	if err != nil {
		t.Fatalf("Load rotated config: %v", err)
	}
	if rotatedCfg.PairToken != "third-pair-token-003" {
		t.Fatalf("rotated PairToken = %q, want %q", rotatedCfg.PairToken, "third-pair-token-003")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "config-") && strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("stray temp file left behind: %s", entry.Name())
		}
	}

	// 4. Rejects empty path and invalid tokens.
	if err := SavePairToken("", "valid-pair-token-1234"); err == nil {
		t.Fatal("expected error for empty path")
	}
	if err := SavePairToken(existingPath, "bad/token"); err == nil {
		t.Fatal("expected error for invalid token")
	}
}

func TestEnsurePairTokenGenerateReuseAndRegenerate(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	if err := EnsureDefaultFile(p); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(p, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PairToken != "" {
		t.Fatalf("expected empty initial PairToken, got %q", cfg.PairToken)
	}

	// 1. Generates and persists on first run.
	tok1, err := EnsurePairToken(p, &cfg)
	if err != nil {
		t.Fatalf("EnsurePairToken first run: %v", err)
	}
	if !token.Valid(tok1) || cfg.PairToken != tok1 {
		t.Fatalf("unexpected first token: %q (cfg=%q)", tok1, cfg.PairToken)
	}
	firstBytes, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}

	// 2. Reuses existing valid token without rewriting disk.
	reloaded, err := Load(p, false)
	if err != nil {
		t.Fatal(err)
	}
	tok2, err := EnsurePairToken(p, &reloaded)
	if err != nil {
		t.Fatalf("EnsurePairToken second run: %v", err)
	}
	if tok2 != tok1 {
		t.Fatalf("expected reused token %q, got %q", tok1, tok2)
	}
	secondBytes, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(secondBytes) != string(firstBytes) {
		t.Fatalf("EnsurePairToken rewrote config file unnecessarily")
	}

	// 3. Regenerates if stored PairToken is invalid.
	if err := os.WriteFile(p, []byte(`{"pairToken": "bad/tok"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	badCfg, err := Load(p, false)
	if err != nil {
		t.Fatal(err)
	}
	tok3, err := EnsurePairToken(p, &badCfg)
	if err != nil {
		t.Fatalf("EnsurePairToken regenerate: %v", err)
	}
	if !token.Valid(tok3) || tok3 == "bad/tok" || badCfg.PairToken != tok3 {
		t.Fatalf("expected regenerated valid token, got %q", tok3)
	}
	afterRegen, err := Load(p, false)
	if err != nil {
		t.Fatal(err)
	}
	if afterRegen.PairToken != tok3 {
		t.Fatalf("persisted token = %q, want %q", afterRegen.PairToken, tok3)
	}
}
