package web

import "embed"

// Static is the embedded filesystem containing web/static/.
//
//go:embed static
var Static embed.FS
