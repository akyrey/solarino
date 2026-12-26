// Package web holds the built web app. Run "pnpm build" in this folder before building the program.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// App returns the files of the built web app.
func App() (fs.FS, error) { return fs.Sub(files, "dist") }
