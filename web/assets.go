// Package web embeds the dashboard built by Vite.
package web

import "embed"

//go:embed dist/index.html dist/assets
var Files embed.FS
