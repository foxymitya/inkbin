package typograph

import (
	"strings"
	"testing"
)

func TestProcessText(t *testing.T) {
	tests := []struct {
		name   string
		locale string
		in     string
		want   string
	}{
		{
			name:   "ru simple quotes",
			locale: "ru",
			in:     `Привет, "мир"!`,
			want:   "Привет, «мир»!",
		},
		{
			name:   "ru nested quotes",
			locale: "ru",
			in:     `Он сказал: "Компания "Рога" работает".`,
			want:   "Он сказал: «Компания „Рога“ работает».",
		},
		{
			name:   "en quotes and apostrophe",
			locale: "en",
			in:     `It's "fast" and "really "clean""...`,
			want:   "It’s “fast” and\u00A0“really ‘clean’”…",
		},
		{
			name:   "ru dashes and prepositions",
			locale: "ru",
			in:     "Inkbin - движок в Go и на SQLite",
			want:   "Inkbin\u00A0— движок в\u00A0Go и\u00A0на\u00A0SQLite",
		},
		{
			name:   "en articles and prepositions",
			locale: "en",
			in:     "A blog in the cloud - fast",
			want:   "A\u00A0blog in\u00A0the\u00A0cloud\u00A0— fast",
		},
		{
			name:   "numeric range vs iso date",
			locale: "en",
			in:     "Years 1990-2026 on 2026-12-14",
			want:   "Years 1990–2026 on\u00A02026-12-14",
		},
		{
			name:   "number symbols",
			locale: "ru",
			in:     "Глава № 5, § 12",
			want:   "Глава №\u00A05, §\u00A012",
		},
		{
			name:   "urls preserved verbatim",
			locale: "ru",
			in:     `Ссылка в https://example.com/a-b--c/test... и готово`,
			want:   "Ссылка в\u00A0https://example.com/a-b--c/test... и\u00A0готово",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ProcessText(tc.in, tc.locale)
			if got != tc.want {
				t.Errorf("\ngot:  %q\nwant: %q", got, tc.want)
			}
		})
	}
}

func TestProcessHTMLProtectsCodeAndAttributes(t *testing.T) {
	in := `<p>Он сказал: "<strong>привет</strong>" - в <code>fmt.Println("a - b...")</code> и <a href="https://example.com/a-b" title="raw-attr">ссылка</a>.</p><pre><code>x := "raw" -- 1-2</code></pre>`
	got := ProcessHTML(in, "ru")

	if !strings.Contains(got, `«<strong>привет</strong>»`) {
		t.Errorf("expected smart quotes across inline tag, got: %s", got)
	}
	if !strings.Contains(got, `<code>fmt.Println("a - b...")</code>`) {
		t.Errorf("expected inline code untouched, got: %s", got)
	}
	if !strings.Contains(got, `<pre><code>x := "raw" -- 1-2</code></pre>`) {
		t.Errorf("expected pre/code untouched, got: %s", got)
	}
	if !strings.Contains(got, `href="https://example.com/a-b" title="raw-attr"`) {
		t.Errorf("expected HTML attributes untouched, got: %s", got)
	}
	if !strings.Contains(got, "\u00A0— в\u00A0<code>") {
		t.Errorf("expected nbsp before dash and after preposition, got: %s", got)
	}
}
