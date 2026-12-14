package markdown

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
	"unicode"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	xhtml "golang.org/x/net/html"

	"github.com/foxymitya/inkbin/internal/typograph"
)

// Options controls Markdown rendering behavior.
type Options struct {
	Locale       string
	AllowRawHTML bool
}

// Result contains all derived outputs of rendering a Markdown document.
type Result struct {
	HTML        string
	PlainText   string
	ReadingTime int
}

// Renderer renders Markdown with Inkbin extensions (sidenotes, footnotes, callouts,
// Chroma syntax highlighting) and locale-aware typography.
type Renderer struct {
	safeGM   goldmark.Markdown
	unsafeGM goldmark.Markdown
}

// New constructs a reusable Renderer.
func New() *Renderer {
	return &Renderer{
		safeGM:   newGoldmark(false),
		unsafeGM: newGoldmark(true),
	}
}

func newGoldmark(allowRawHTML bool) goldmark.Markdown {
	exts := []goldmark.Extender{
		extension.GFM,
		extension.Footnote,
		highlighting.NewHighlighting(
			highlighting.WithFormatOptions(
				chromahtml.WithClasses(true),
				chromahtml.TabWidth(4),
			),
		),
	}
	rendererOpts := []goldmark.Option{
		goldmark.WithExtensions(exts...),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
	}
	if allowRawHTML {
		rendererOpts = append(rendererOpts, goldmark.WithRendererOptions(gmhtml.WithUnsafe()))
	}
	return goldmark.New(rendererOpts...)
}

// Render converts Markdown source into typographed HTML, plain text for FTS5,
// and estimated reading time in minutes.
func (r *Renderer) Render(src string, opts Options) (Result, error) {
	// 1. Pre-process inline sidenotes ^[text] outside fenced/inline code blocks into safe placeholders.
	prepared, sidenotes := extractSidenotes(src)

	gm := r.safeGM
	if opts.AllowRawHTML {
		gm = r.unsafeGM
	}

	var buf bytes.Buffer
	if err := gm.Convert([]byte(prepared), &buf); err != nil {
		return Result{}, fmt.Errorf("convert markdown: %w", err)
	}

	rendered := buf.String()

	// 2. Transform callout blockquotes (> [!NOTE], > [!TIP], > [!WARNING], > [!IMPORTANT], > [!ASIDE]).
	rendered = transformCallouts(rendered)

	// 3. Re-inject rendered inline sidenotes (pure CSS margin notes).
	for i, noteMD := range sidenotes {
		var noteBuf bytes.Buffer
		if err := gm.Convert([]byte(noteMD), &noteBuf); err != nil {
			return Result{}, fmt.Errorf("convert sidenote %d: %w", i+1, err)
		}
		inner := stripSingleParagraph(strings.TrimSpace(noteBuf.String()))
		id := fmt.Sprintf("sn-%d", i+1)
		widget := fmt.Sprintf(
			`<span class="sidenote-wrap"><label for="%s" class="sidenote-number" aria-label="Note %d"></label><input type="checkbox" id="%s" class="sidenote-toggle"><span class="sidenote">%s</span></span>`,
			id, i+1, id, inner,
		)
		placeholder := fmt.Sprintf("INKBINSIDENOTE%dEND", i)
		rendered = strings.Replace(rendered, placeholder, widget, 1)
	}

	// 4. Apply locale-aware server typography safely over HTML.
	rendered = typograph.ProcessHTML(rendered, opts.Locale)

	// 5. Extract plain text for FTS5 indexing and compute reading time.
	plain := ExtractPlainText(rendered)
	readMin := EstimateReadingTime(plain)

	return Result{
		HTML:        rendered,
		PlainText:   plain,
		ReadingTime: readMin,
	}, nil
}

// ExtractPlainText strips HTML tags and normalizes whitespace for FTS5 search.
func ExtractPlainText(htmlStr string) string {
	z := xhtml.NewTokenizer(strings.NewReader(htmlStr))
	var b strings.Builder
	skipDepth := 0
	for {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			if z.Err() == io.EOF {
				return collapseSpaces(b.String())
			}
			return collapseSpaces(b.String())
		case xhtml.StartTagToken:
			tn, _ := z.TagName()
			name := strings.ToLower(string(tn))
			if name == "script" || name == "style" {
				skipDepth++
			}
			if isWordBreakTag(name) {
				b.WriteByte(' ')
			}
		case xhtml.EndTagToken:
			tn, _ := z.TagName()
			name := strings.ToLower(string(tn))
			if (name == "script" || name == "style") && skipDepth > 0 {
				skipDepth--
			}
			if isWordBreakTag(name) {
				b.WriteByte(' ')
			}
		case xhtml.TextToken:
			if skipDepth > 0 {
				continue
			}
			b.WriteString(html.UnescapeString(z.Token().Data))
		}
	}
}

// EstimateReadingTime calculates reading time in minutes (200 words/min, min 1).
func EstimateReadingTime(plainText string) int {
	words := 0
	inWord := false
	for _, r := range plainText {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if !inWord {
				words++
				inWord = true
			}
		} else {
			inWord = false
		}
	}
	mins := (words + 199) / 200
	if mins < 1 {
		return 1
	}
	return mins
}

// MakeExcerpt returns a clean text excerpt up to maxRunes characters.
func MakeExcerpt(plainText string, maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = 200
	}
	runes := []rune(strings.TrimSpace(plainText))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	cut := maxRunes
	for cut > maxRunes/2 && !unicode.IsSpace(runes[cut]) {
		cut--
	}
	return strings.TrimSpace(string(runes[:cut])) + "…"
}

func isWordBreakTag(name string) bool {
	switch name {
	case "p", "div", "br", "li", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "aside", "pre", "tr", "td", "th", "hr":
		return true
	}
	return false
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func stripSingleParagraph(s string) string {
	if strings.HasPrefix(s, "<p>") && strings.HasSuffix(s, "</p>") && strings.Count(s, "<p>") == 1 {
		return strings.TrimSuffix(strings.TrimPrefix(s, "<p>"), "</p>")
	}
	return s
}

// extractSidenotes extracts inline sidenotes `^[...]` outside fenced/inline code.
func extractSidenotes(src string) (string, []string) {
	var out strings.Builder
	var notes []string

	lines := strings.Split(src, "\n")
	inFence := false
	for li, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			out.WriteString(line)
		} else if inFence {
			out.WriteString(line)
		} else {
			out.WriteString(extractSidenotesLine(line, &notes))
		}
		if li < len(lines)-1 {
			out.WriteByte('\n')
		}
	}
	return out.String(), notes
}

func extractSidenotesLine(line string, notes *[]string) string {
	var b strings.Builder
	inCode := false
	for i := 0; i < len(line); {
		if line[i] == '`' {
			inCode = !inCode
			b.WriteByte(line[i])
			i++
			continue
		}
		if !inCode && i+1 < len(line) && line[i] == '^' && line[i+1] == '[' {
			// Find matching closing ']' accounting for nested brackets (e.g. markdown links inside sidenote)
			depth := 1
			j := i + 2
			for j < len(line) && depth > 0 {
				if line[j] == '[' {
					depth++
				} else if line[j] == ']' {
					depth--
				}
				j++
			}
			if depth == 0 {
				noteBody := strings.TrimSpace(line[i+2 : j-1])
				idx := len(*notes)
				*notes = append(*notes, noteBody)
				fmt.Fprintf(&b, "INKBINSIDENOTE%dEND", idx)
				i = j
				continue
			}
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

var calloutRe = regexp.MustCompile(`(?s)<blockquote>\s*<p>\[!(NOTE|TIP|WARNING|IMPORTANT|ASIDE)\]\s*(?:<br\s*/?>\s*|\n)?(.*?)</blockquote>`)

func transformCallouts(rendered string) string {
	return calloutRe.ReplaceAllStringFunc(rendered, func(m string) string {
		sub := calloutRe.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		kind := strings.ToLower(sub[1])
		body := strings.TrimSpace(sub[2])
		return fmt.Sprintf(`<aside class="callout callout-%s"><p>%s</aside>`, kind, body)
	})
}
