package plugins

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadPluginsOrderAndSlots(t *testing.T) {
	fsys := fstest.MapFS{
		"02-analytics.head.html": {Data: []byte(`<meta name="test" content="2">`)},
		"01-font.head.html":      {Data: []byte(`<link rel="preconnect" href="https://example.com">`)},
		"01-script.footer.html":  {Data: []byte(`<script>console.log("ok")</script>`)},
		"01-comments.post.html":  {Data: []byte(`<div id="comments"></div>`)},
		"ignored.txt":            {Data: []byte(`should be ignored`)},
	}

	sn, err := Load(fsys)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	head := string(sn.Head)
	if strings.Index(head, "preconnect") > strings.Index(head, `content="2"`) {
		t.Fatalf("expected alphabetical head ordering, got: %s", head)
	}
	if !strings.Contains(string(sn.Footer), `console.log("ok")`) {
		t.Fatalf("missing footer snippet: %s", sn.Footer)
	}
	if !strings.Contains(string(sn.Post), `id="comments"`) {
		t.Fatalf("missing post snippet: %s", sn.Post)
	}
}
