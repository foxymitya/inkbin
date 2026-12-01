package i18n

import (
	"testing"
	"testing/fstest"

	"github.com/foxymitya/inkbin/embedfs"
)

func TestEmbeddedDictionariesCheck(t *testing.T) {
	issues, err := Check(embedfs.Lang())
	if err != nil {
		t.Fatalf("Check returned error: %v", err)
	}
	if len(issues) > 0 {
		for _, is := range issues {
			t.Errorf("i18n issue: %s", is.String())
		}
	}
}

func TestBundleTranslateAndFallback(t *testing.T) {
	b, err := Load(embedfs.Lang())
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got := b.T("ru", "common.save"); got != "Сохранить" {
		t.Fatalf("got %q, want Сохранить", got)
	}
	if got := b.T("en", "setup.step_indicator", 2, 3); got != "Step 2 of 3" {
		t.Fatalf("got %q, want Step 2 of 3", got)
	}
	// Unknown locale falls back to en
	if got := b.T("fr", "common.save"); got != "Save" {
		t.Fatalf("got %q, want Save", got)
	}
	// Unknown key falls back to key itself
	if got := b.T("en", "missing.key"); got != "missing.key" {
		t.Fatalf("got %q, want missing.key", got)
	}
}

func TestCheckDetectsIssues(t *testing.T) {
	fsys := fstest.MapFS{
		"en.json":  {Data: []byte(`{"a":"Hello %s","b":"Count %d"}`)},
		"xx.json":  {Data: []byte(`{"a":"Привет %d","extra":"oops"}`)},
		"bad.json": {Data: []byte(`{not valid json`)},
	}

	issues, err := Check(fsys)
	if err != nil {
		t.Fatalf("Check error: %v", err)
	}
	// Expect 4 issues: bad.json invalid JSON, xx.json placeholder mismatch on a, missing b, extra key
	if len(issues) != 4 {
		t.Fatalf("expected 4 issues, got %d: %v", len(issues), issues)
	}
}
