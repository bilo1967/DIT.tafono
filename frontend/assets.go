package frontend

import "embed"

// Assets contains the application pages served by Wails.
//go:embed *.html *.css *.js
var Assets embed.FS
