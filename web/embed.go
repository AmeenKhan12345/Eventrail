package web

import (
	"embed"
	"io/fs"
)

// distEmbed holds the Vite production build under dist/.
// A committed placeholder file keeps the directory non-empty so `go build`
// works before the first `make web-build`. The real UI is index.html.
//
//go:embed all:dist
var distEmbed embed.FS

// Dist returns the embedded dashboard files rooted at dist/.
func Dist() fs.FS {
	sub, err := fs.Sub(distEmbed, "dist")
	if err != nil {
		// embed layout is fixed at compile time; a failure here is a bug.
		panic("web: embed dist: " + err.Error())
	}
	return sub
}

// HasIndex reports whether a real dashboard index.html is present.
func HasIndex(fsys fs.FS) bool {
	f, err := fsys.Open("index.html")
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}
