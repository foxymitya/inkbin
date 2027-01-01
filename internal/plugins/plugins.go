package plugins

import (
	"fmt"
	"html/template"
	"io/fs"
	"sort"
	"strings"
)

// Snippets holds HTML/JS/CSS fragments loaded from ./plugins/*.
type Snippets struct {
	Head   template.HTML
	Footer template.HTML
	Post   template.HTML
}

// Load scans fsys for extension fragments:
//   - *.head.html   -> injected before </head>
//   - *.footer.html -> injected before </body>
//   - *.post.html   -> injected after article content on post pages
//
// Files are concatenated in alphabetical order. Missing directory returns empty snippets.
func Load(fsys fs.FS) (Snippets, error) {
	if fsys == nil {
		return Snippets{}, nil
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return Snippets{}, nil
	}

	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".html") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	var headB, footerB, postB strings.Builder
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return Snippets{}, fmt.Errorf("read plugin %s: %w", name, err)
		}
		switch {
		case strings.HasSuffix(name, ".head.html"):
			headB.Write(raw)
			headB.WriteByte('\n')
		case strings.HasSuffix(name, ".footer.html"):
			footerB.Write(raw)
			footerB.WriteByte('\n')
		case strings.HasSuffix(name, ".post.html"):
			postB.Write(raw)
			postB.WriteByte('\n')
		}
	}

	return Snippets{
		Head:   template.HTML(headB.String()),
		Footer: template.HTML(footerB.String()),
		Post:   template.HTML(postB.String()),
	}, nil
}
