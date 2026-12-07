package token

import (
	"strings"
	"testing"
)

func TestGenerateAndMatch(t *testing.T) {
	t1, err := Generate()
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if len(t1) != 22 {
		t.Fatalf("expected 22-char token, got %d (%q)", len(t1), t1)
	}
	if strings.ContainsAny(t1, "+/=") {
		t.Fatalf("token contains non-URL-safe characters: %q", t1)
	}

	t2, err := Generate()
	if err != nil {
		t.Fatalf("second Generate returned error: %v", err)
	}
	if t1 == t2 {
		t.Fatalf("expected unique tokens, got duplicate %q", t1)
	}

	if !Match(t1, t1) {
		t.Fatal("Match returned false for identical tokens")
	}
	if Match(t1, t2) {
		t.Fatal("Match returned true for different tokens")
	}
	if Match("", t1) || Match(t1, "") || Match("", "") {
		t.Fatal("Match should reject empty tokens")
	}
}

func TestValid(t *testing.T) {
	generated, err := Generate()
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if !Valid(generated) {
		t.Fatalf("Valid rejected generated token %q", generated)
	}
	if !Valid("custom-token_123") {
		t.Fatal("Valid rejected valid 16-char URL-safe token")
	}

	invalid := []string{
		"",
		"short",
		strings.Repeat("a", 129),
		"has space 12345678",
		"has/slash12345678",
		"has?query12345678",
		"has+plus=12345678",
	}
	for _, tok := range invalid {
		if Valid(tok) {
			t.Errorf("Valid(%q) = true, want false", tok)
		}
	}
}
