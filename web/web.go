// Package web holds the dashboard's pages, built into the program.
package web

import (
	"embed"
	"io/fs"
)

// The all: prefix takes in dist/.gitkeep, so this compiles before the pages have been built.
//
//go:embed all:dist
var dist embed.FS

// Files is the output of "npm run build".
func Files() fs.FS {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}

	return files
}
