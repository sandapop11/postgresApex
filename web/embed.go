// Package web embeds the built single-page app.
package web

import "embed"

// Dist is web/dist (npm run build output); only .gitkeep exists before the first build.
//
//go:embed all:dist
var Dist embed.FS
