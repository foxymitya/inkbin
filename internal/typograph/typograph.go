package typograph

import (
	"html"
	"io"
	"regexp"
	"strings"
	"unicode"

	xhtml "golang.org/x/net/html"
)

const nbsp = "\u00A0"

var skipTags = map[string]bool{
	"code":     true,
	"pre":      true,
	"kbd":      true,
	"samp":     true,
	"var":      true,
	"script":   true,
	"style":    true,
	"textarea": true,
	"math":     true,
	"svg":      true,
}

var blockTags = map[string]bool{
	"p":          true,
	"div":        true,
	"li":         true,
	"blockquote": true,
	"h1":         true,
	"h2":         true,
	"h3":         true,
	"h4":         true,
	"h5":         true,
	"h6":         true,
	"td":         true,
	"th":         true,
	"figcaption": true,
	"aside":      true,
	"article":    true,
	"section":    true,
}

var (
	urlRe       = regexp.MustCompile(`https?://[^\s<>"']+|mailto:[^\s<>"']+`)
	numRangeRe  = regexp.MustCompile(`(^|[^\d-])(\d{1,4})-(\d{1,4})([^\d-]|$)`)
	numSymbolRe = regexp.MustCompile(`([№§])\s+(\d)`)

	// Short RU prepositions/conjunctions that should bind to the next word.
	ruPreps = map[string]bool{
		"в": true, "во": true, "к": true, "ко": true, "с": true, "со": true,
		"у": true, "о": true, "об": true, "от": true, "до": true, "из": true,
		"за": true, "на": true, "не": true, "ни": true, "но": true, "по": true,
		"и": true, "а": true, "да": true, "то": true, "же": true, "ли": true,
		"бы": true, "для": true, "без": true, "при": true, "про": true, "под": true,
		"над": true, "как": true, "или": true, "где": true, "что": true,
	}

	// Short EN articles/prepositions/conjunctions.
	enPreps = map[string]bool{
		"a": true, "an": true, "the": true, "in": true, "on": true, "at": true,
		"to": true, "of": true, "by": true, "or": true, "as": true, "is": true,
		"it": true, "be": true, "if": true, "no": true, "so": true, "up": true,
		"for": true, "and": true, "but": true, "not": true,
	}
)

type state struct {
	locale     string
	quoteDepth int
}

// ProcessHTML applies locale-aware typography to an HTML fragment while
// preserving all HTML tags, attributes, URLs, and code/pre/kbd/script/style blocks.
func ProcessHTML(input, locale string) string {
	if input == "" {
		return ""
	}
	st := &state{locale: normalizeLocale(locale)}
	z := xhtml.NewTokenizer(strings.NewReader(input))

	var out strings.Builder
	out.Grow(len(input) + 32)
	skipDepth := 0

	for {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			if z.Err() == io.EOF {
				return out.String()
			}
			return out.String()

		case xhtml.StartTagToken:
			raw := string(z.Raw())
			tn, _ := z.TagName()
			name := strings.ToLower(string(tn))
			if skipTags[name] {
				skipDepth++
			}
			if blockTags[name] {
				st.quoteDepth = 0
			}
			out.WriteString(raw)

		case xhtml.EndTagToken:
			raw := string(z.Raw())
			tn, _ := z.TagName()
			name := strings.ToLower(string(tn))
			if skipTags[name] && skipDepth > 0 {
				skipDepth--
			}
			if blockTags[name] {
				st.quoteDepth = 0
			}
			out.WriteString(raw)

		case xhtml.SelfClosingTagToken, xhtml.CommentToken, xhtml.DoctypeToken:
			out.Write(z.Raw())

		case xhtml.TextToken:
			if skipDepth > 0 {
				out.Write(z.Raw())
				continue
			}
			txt := z.Token().Data
			// Text tokens inside HTML may be immediately followed by an inline tag (e.g. `в <code>...</code>`).
			processed := st.processSegment(txt, true)
			out.WriteString(html.EscapeString(processed))
		}
	}
}

// ProcessText applies locale-aware typography to plain text (without HTML parsing).
func ProcessText(input, locale string) string {
	if input == "" {
		return ""
	}
	st := &state{locale: normalizeLocale(locale)}
	return st.processSegment(input, false)
}

func normalizeLocale(locale string) string {
	loc := strings.ToLower(strings.TrimSpace(locale))
	if strings.HasPrefix(loc, "ru") {
		return "ru"
	}
	return "en"
}

// processSegment splits around URLs so URLs remain untouched.
func (st *state) processSegment(s string, bindTrailing bool) string {
	locs := urlRe.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return st.processPlain(s, bindTrailing)
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	last := 0
	for _, loc := range locs {
		if loc[0] > last {
			// Segment precedes a URL, so bind trailing short preposition space to the URL.
			b.WriteString(st.processPlain(s[last:loc[0]], true))
		}
		b.WriteString(s[loc[0]:loc[1]])
		last = loc[1]
	}
	if last < len(s) {
		b.WriteString(st.processPlain(s[last:], bindTrailing))
	}
	return b.String()
}

func (st *state) processPlain(s string, bindTrailing bool) string {
	// 1. Ellipsis and explicit dashes
	s = strings.ReplaceAll(s, "...", "…")
	s = strings.ReplaceAll(s, "---", "—")
	s = strings.ReplaceAll(s, "--", "–")

	// 2. Spaced hyphen -> nbsp + em-dash + space
	s = strings.ReplaceAll(s, " - ", nbsp+"— ")
	s = strings.ReplaceAll(s, " — ", nbsp+"— ")

	// 3. Numeric ranges (e.g. 1990-2026 -> 1990–2026), avoiding ISO dates like 2026-12-14
	s = numRangeRe.ReplaceAllString(s, "${1}${2}–${3}${4}")

	// 4. Symbols № and § bind to following number
	s = numSymbolRe.ReplaceAllString(s, "${1}"+nbsp+"${2}")

	// 5. Smart quotes (and English apostrophes)
	s = st.replaceQuotes(s)

	// 6. Non-breaking spaces after short prepositions/conjunctions
	s = bindShortWords(s, st.locale, bindTrailing)

	return s
}

func (st *state) replaceQuotes(s string) string {
	runes := []rune(s)
	var b strings.Builder
	b.Grow(len(s) + 16)

	for i, r := range runes {
		switch r {
		case '"':
			var prev, next rune
			if i > 0 {
				prev = runes[i-1]
			}
			if i+1 < len(runes) {
				next = runes[i+1]
			}
			// Determine whether this quote opens or closes.
			isOpen := st.quoteDepth == 0
			if st.quoteDepth > 0 {
				// If preceded by space or opening bracket and followed by non-space, it's a nested open quote.
				if (prev == 0 || unicode.IsSpace(prev) || prev == '(' || prev == '[' || prev == '«' || prev == '“') &&
					next != 0 && !unicode.IsSpace(next) && !isClosingPunct(next) {
					isOpen = true
				} else {
					isOpen = false
				}
			}

			if isOpen {
				st.quoteDepth++
				b.WriteRune(st.openQuote(st.quoteDepth))
			} else {
				b.WriteRune(st.closeQuote(st.quoteDepth))
				if st.quoteDepth > 0 {
					st.quoteDepth--
				}
			}

		case '\'':
			// Convert straight apostrophe in contractions / possessives (e.g., don't, users', '90s)
			var prev, next rune
			if i > 0 {
				prev = runes[i-1]
			}
			if i+1 < len(runes) {
				next = runes[i+1]
			}
			if (unicode.IsLetter(prev) && unicode.IsLetter(next)) ||
				(unicode.IsLetter(prev) && (next == 0 || unicode.IsSpace(next) || isClosingPunct(next))) ||
				((prev == 0 || unicode.IsSpace(prev)) && unicode.IsDigit(next)) {
				b.WriteRune('’')
			} else {
				b.WriteRune(r)
			}

		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (st *state) openQuote(depth int) rune {
	if st.locale == "ru" {
		if depth <= 1 {
			return '«'
		}
		return '„'
	}
	if depth <= 1 {
		return '“'
	}
	return '‘'
}

func (st *state) closeQuote(depth int) rune {
	if st.locale == "ru" {
		if depth <= 1 {
			return '»'
		}
		return '“'
	}
	if depth <= 1 {
		return '”'
	}
	return '’'
}

func isClosingPunct(r rune) bool {
	switch r {
	case '.', ',', '!', '?', ':', ';', ')', ']', '}', '»', '”', '’', '…':
		return true
	}
	return false
}

func bindShortWords(s, locale string, bindTrailing bool) string {
	preps := enPreps
	if locale == "ru" {
		preps = ruPreps
	}

	runes := []rune(s)
	n := len(runes)
	var b strings.Builder
	b.Grow(len(s) + 16)

	i := 0
	for i < n {
		if unicode.IsLetter(runes[i]) {
			start := i
			for i < n && unicode.IsLetter(runes[i]) {
				i++
			}
			word := string(runes[start:i])
			b.WriteString(word)

			// Check if word is preceded by start/space/open-quote/open-paren and followed by a single ASCII space + word/digit/quote (or end-of-segment before inline tag/URL)
			validBefore := start == 0 || unicode.IsSpace(runes[start-1]) ||
				runes[start-1] == '«' || runes[start-1] == '“' || runes[start-1] == '„' ||
				runes[start-1] == '(' || runes[start-1] == '[' || runes[start-1] == '—'
			hasNextWord := i+1 < n && !unicode.IsSpace(runes[i+1])
			isTrailingSpace := bindTrailing && i == n-1
			if validBefore && preps[strings.ToLower(word)] && i < n && runes[i] == ' ' && (hasNextWord || isTrailingSpace) {
				b.WriteString(nbsp)
				i++ // consume the ASCII space
			}
		} else {
			b.WriteRune(runes[i])
			i++
		}
	}
	return b.String()
}
