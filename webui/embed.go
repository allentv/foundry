// Package webui embeds the static factory board bundle. The dashboard
// handler serves IndexHTML at "/" and the page polls /api/board itself;
// there is no build step beyond go:embed.
package webui

import _ "embed"

// IndexHTML is the board's single-page UI (inline CSS and vanilla JS).
//
//go:embed index.html
var IndexHTML []byte
