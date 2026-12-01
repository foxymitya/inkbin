package assets

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestOverlayFSOverrideAndFallback(t *testing.T) {
	base := fstest.MapFS{
		"en.json": {Data: []byte(`{"k":"base-en"}`)},
		"ru.json": {Data: []byte(`{"k":"base-ru"}`)},
	}

	localDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(localDir, "ru.json"), []byte(`{"k":"local-ru"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "de.json"), []byte(`{"k":"local-de"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	overlay := NewOverlayFS(localDir, base)

	// Overridden file comes from localDir
	gotRU, err := fs.ReadFile(overlay, "ru.json")
	if err != nil {
		t.Fatalf("read ru.json: %v", err)
	}
	if string(gotRU) != `{"k":"local-ru"}` {
		t.Fatalf("expected local override, got %s", gotRU)
	}

	// Non-overridden file falls back to base
	gotEN, err := fs.ReadFile(overlay, "en.json")
	if err != nil {
		t.Fatalf("read en.json: %v", err)
	}
	if string(gotEN) != `{"k":"base-en"}` {
		t.Fatalf("expected base fallback, got %s", gotEN)
	}

	// ReadDir merges and sorts deduplicated entries
	entries, err := fs.ReadDir(overlay, ".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 merged entries, got %d", len(entries))
	}
	want := []string{"de.json", "en.json", "ru.json"}
	for i, w := range want {
		if entries[i].Name() != w {
			t.Fatalf("entry[%d] = %s, want %s", i, entries[i].Name(), w)
		}
	}
}
