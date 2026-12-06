// Package qr generates crisp SVG QR codes for local QuickDrop session URLs.
package qr

import (
	"errors"
	"fmt"
	"strings"

	"rsc.io/qr"
)

const quietZoneModules = 4

// GenerateSVG encodes content as a QR code and renders it as a crisp SVG with a 4-module white quiet zone.
func GenerateSVG(content string) (string, error) {
	if strings.TrimSpace(content) == "" {
		return "", errors.New("qr content cannot be empty")
	}

	code, err := qr.Encode(content, qr.M)
	if err != nil {
		return "", err
	}

	size := code.Size
	total := size + quietZoneModules*2

	var path strings.Builder
	path.Grow(size * size * 4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if code.Black(x, y) {
				fmt.Fprintf(&path, "M%d,%dh1v1h-1z", x+quietZoneModules, y+quietZoneModules)
			}
		}
	}

	var svg strings.Builder
	svg.Grow(path.Len() + 220)
	fmt.Fprintf(
		&svg,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="100%%" height="100%%" shape-rendering="crispEdges" role="img" aria-label="QuickDrop QR code">`,
		total, total,
	)
	svg.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)
	fmt.Fprintf(&svg, `<path fill="#000000" d="%s"/>`, path.String())
	svg.WriteString(`</svg>`)

	return svg.String(), nil
}
