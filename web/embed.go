// Package web embeds static assets for the QuickDrop mobile upload UI.
package web

import "embed"

// Assets holds the embedded mobile web files under mobile/.
//
//go:embed mobile
var Assets embed.FS
