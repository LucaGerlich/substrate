package editorfs

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var raw embed.FS

// Assets returns the editor build output as an fs.FS rooted at the dist/ directory.
// This strips the "dist/" prefix so files are accessed as "index.html", "assets/...", etc.
func Assets() (fs.FS, error) {
	return fs.Sub(raw, "dist")
}
