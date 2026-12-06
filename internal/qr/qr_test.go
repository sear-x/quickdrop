package qr

import (
	"strings"
	"testing"
)

func TestGenerateSVG(t *testing.T) {
	svg, err := GenerateSVG("http://192.168.1.42:8787/s/abc123/")
	if err != nil {
		t.Fatalf("GenerateSVG returned unexpected error: %v", err)
	}

	checks := []string{
		"<svg",
		`viewBox="0 0 `,
		`shape-rendering="crispEdges"`,
		`fill="#ffffff"`,
		`fill="#000000"`,
		"</svg>",
	}
	for _, want := range checks {
		if !strings.Contains(svg, want) {
			t.Errorf("generated SVG missing %q", want)
		}
	}
}

func TestGenerateSVGRejectsEmpty(t *testing.T) {
	for _, input := range []string{"", "   \t\n"} {
		if _, err := GenerateSVG(input); err == nil {
			t.Errorf("GenerateSVG(%q) succeeded, expected error", input)
		}
	}
}
