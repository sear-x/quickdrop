// Package web embeds static assets for the QuickDrop mobile and desktop UIs.
package web

import "embed"

// Assets holds the embedded web files under mobile/ and desktop/.
//
//go:embed mobile desktop
var Assets embed.FS
