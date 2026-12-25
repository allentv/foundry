// Package webui embeds the built factory board bundle (webui/dist). The
// dist tree is committed output of the Vite build (`pnpm build`); the
// dashboard handler serves files from this file system and the page polls
// /api/board itself.
package webui

import "embed"

// Dist is the compiled UI: index.html plus the hashed assets Vite emitted.
//
//go:embed all:dist
var Dist embed.FS
