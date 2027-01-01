package embedfs

import (
	"embed"
	"io/fs"
)

//go:embed all:admin all:fonts all:lang all:themes
var rawFS embed.FS

// Admin returns the embedded admin templates and static assets filesystem.
func Admin() fs.FS {
	sub, err := fs.Sub(rawFS, "admin")
	if err != nil {
		panic(err)
	}
	return sub
}

// Lang returns the embedded localization dictionaries filesystem.
func Lang() fs.FS {
	sub, err := fs.Sub(rawFS, "lang")
	if err != nil {
		panic(err)
	}
	return sub
}

// Themes returns the embedded themes filesystem.
func Themes() fs.FS {
	sub, err := fs.Sub(rawFS, "themes")
	if err != nil {
		panic(err)
	}
	return sub
}

// Fonts returns the embedded TTF fonts filesystem used by the OG generator.
func Fonts() fs.FS {
	sub, err := fs.Sub(rawFS, "fonts")
	if err != nil {
		panic(err)
	}
	return sub
}
