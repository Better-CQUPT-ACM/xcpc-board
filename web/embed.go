// Package web contains only the production frontend needed by the server.
package web

import "embed"

//go:embed dist/index.html dist/board.html dist/mark.svg dist/assets/* all:dist/xcpcio
var Files embed.FS
