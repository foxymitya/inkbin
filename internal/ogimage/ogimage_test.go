package ogimage

import (
	"bytes"
	"image/png"
	"os"
	"testing"

	"github.com/foxymitya/inkbin/embedfs"
)

func TestGenerateAndCacheOGImage(t *testing.T) {
	cacheDir := t.TempDir()
	gen, err := NewGenerator(embedfs.Fonts(), cacheDir)
	if err != nil {
		t.Fatalf("NewGenerator: %v", err)
	}

	card := Card{
		Slug:      "privet-inkbin",
		Title:     "Как построить сверхбыстрый self-hosted блог на чистом Go без CGO с безупречной типографикой",
		BlogTitle: "Заметки о Go",
		Meta:      "1 янв 2027 · 5 мин чтения",
	}

	pngBytes, err := gen.RenderOrCached(card)
	if err != nil {
		t.Fatalf("RenderOrCached: %v", err)
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	if img.Bounds().Dx() != CardWidth || img.Bounds().Dy() != CardHeight {
		t.Fatalf("dimensions = %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), CardWidth, CardHeight)
	}

	// Second call hits cache and returns identical bytes.
	pngBytes2, err := gen.RenderOrCached(card)
	if err != nil {
		t.Fatalf("second RenderOrCached: %v", err)
	}
	if !bytes.Equal(pngBytes, pngBytes2) {
		t.Fatal("expected identical bytes from disk cache")
	}

	entries, err := os.ReadDir(cacheDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 cached file, got %d err=%v", len(entries), err)
	}

	// Updating title invalidates cache key and generates a fresh PNG.
	card.Title = "Новый заголовок поста"
	pngBytes3, err := gen.RenderOrCached(card)
	if err != nil {
		t.Fatalf("third RenderOrCached: %v", err)
	}
	if bytes.Equal(pngBytes, pngBytes3) {
		t.Fatal("expected regenerated PNG after title change")
	}
	entries2, _ := os.ReadDir(cacheDir)
	if len(entries2) != 2 {
		t.Fatalf("expected 2 cached files after title change, got %d", len(entries2))
	}
}
