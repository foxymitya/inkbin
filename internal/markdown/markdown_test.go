package markdown

import (
	"strings"
	"testing"
)

func TestRenderExtensionsAndTypography(t *testing.T) {
	r := New()
	src := `# Заголовок "Inkbin"

Текст в блоге - быстрый^[Это "заметка" на полях] и чистый[^1].

> [!NOTE]
> Важная "врезка" для читателей.

` + "```go\n" + `package main
func main() { println("raw ^[not a sidenote]") }
` + "```\n\n" + `[^1]: Классическая сноска внизу.`

	res, err := r.Render(src, Options{Locale: "ru"})
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	checks := []string{
		"«Inkbin»",
		`class="sidenote-wrap"`,
		`class="sidenote">Это «заметка» на` + "\u00A0" + `полях</span>`,
		`<aside class="callout callout-note">`,
		"«врезка»",
		`class="chroma"`,
		`raw ^[not a sidenote]`,
		`class="footnotes"`,
	}
	for _, want := range checks {
		if !strings.Contains(res.HTML, want) {
			t.Errorf("expected HTML to contain %q\nfull HTML:\n%s", want, res.HTML)
		}
	}

	if res.ReadingTime < 1 {
		t.Errorf("expected reading time >= 1, got %d", res.ReadingTime)
	}
	if !strings.Contains(res.PlainText, "Заголовок") || strings.Contains(res.PlainText, "<aside") {
		t.Errorf("unexpected PlainText: %q", res.PlainText)
	}
}

func TestRenderEscapesRawHTMLByDefault(t *testing.T) {
	r := New()
	res, err := r.Render(`Hello <script>alert(1)</script>`, Options{Locale: "en"})
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if strings.Contains(res.HTML, "<script>") {
		t.Fatalf("expected raw script tag to be stripped/escaped, got: %s", res.HTML)
	}
}

func TestMakeExcerptAndReadingTime(t *testing.T) {
	words := strings.Repeat("word ", 450)
	if got := EstimateReadingTime(words); got != 3 {
		t.Fatalf("expected 3 min for 450 words, got %d", got)
	}
	ex := MakeExcerpt("One two three four five six seven", 15)
	if !strings.HasSuffix(ex, "…") || len([]rune(ex)) > 16 {
		t.Fatalf("unexpected excerpt: %q", ex)
	}
}
