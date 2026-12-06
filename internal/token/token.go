// Package token generates and verifies session tokens for local QuickDrop URLs.
package token

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
)

const tokenByteLength = 16

// Generate creates a cryptographically random URL-safe session token.
func Generate() (string, error) {
	buf := make([]byte, tokenByteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// Match performs a constant-time comparison between expected and provided tokens.
func Match(expected, provided string) bool {
	if expected == "" || provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) == 1
}
