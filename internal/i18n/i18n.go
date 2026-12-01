package i18n

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

const DefaultLocale = "en"

// LocaleInfo describes an available UI locale.
type LocaleInfo struct {
	Code string
	Name string
}

// Bundle holds loaded translation dictionaries keyed by locale code.
type Bundle struct {
	dicts map[string]map[string]string
}

// Load reads all *.json locale files from fsys into a Bundle.
func Load(fsys fs.FS) (*Bundle, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read lang dir: %w", err)
	}

	b := &Bundle{
		dicts: make(map[string]map[string]string),
	}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		code := strings.TrimSuffix(e.Name(), ".json")
		raw, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, fmt.Errorf("read locale %s: %w", e.Name(), err)
		}
		var dict map[string]string
		if err := json.Unmarshal(raw, &dict); err != nil {
			return nil, fmt.Errorf("parse locale %s: %w", e.Name(), err)
		}
		b.dicts[code] = dict
	}

	if _, ok := b.dicts[DefaultLocale]; !ok {
		return nil, fmt.Errorf("reference locale %s.json not found", DefaultLocale)
	}
	return b, nil
}

// HasLocale reports whether code exists in the bundle.
func (b *Bundle) HasLocale(code string) bool {
	_, ok := b.dicts[code]
	return ok
}

// Locales returns all loaded locales sorted by code.
func (b *Bundle) Locales() []LocaleInfo {
	out := make([]LocaleInfo, 0, len(b.dicts))
	for code, d := range b.dicts {
		name := d["meta.name"]
		if name == "" {
			name = code
		}
		out = append(out, LocaleInfo{Code: code, Name: name})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Code < out[j].Code
	})
	return out
}

// T translates key for locale, falling back to DefaultLocale, then key itself.
func (b *Bundle) T(locale, key string, args ...any) string {
	var msg string
	if d, ok := b.dicts[locale]; ok {
		msg = d[key]
	}
	if msg == "" {
		if d, ok := b.dicts[DefaultLocale]; ok {
			msg = d[key]
		}
	}
	if msg == "" {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}
	return msg
}

// CheckIssue describes a single validation problem in a locale file.
type CheckIssue struct {
	File    string
	Key     string
	Message string
}

func (c CheckIssue) String() string {
	if c.Key == "" {
		return fmt.Sprintf("%s: %s", c.File, c.Message)
	}
	return fmt.Sprintf("%s [%s]: %s", c.File, c.Key, c.Message)
}

var placeholderRe = regexp.MustCompile(`%(?:\[\d+\])?[+#\- 0]*(?:\d+|\*)?(?:\.(?:\d+|\*))?[vTtbcdoqxXUeEfFgGsp]|{{\s*\.[A-Za-z0-9_]+\s*}}`)

func extractPlaceholders(s string) []string {
	matches := placeholderRe.FindAllString(s, -1)
	sort.Strings(matches)
	return matches
}

// Check validates all *.json locale files in fsys against en.json.
func Check(fsys fs.FS) ([]CheckIssue, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read lang dir: %w", err)
	}

	var issues []CheckIssue
	parsed := make(map[string]map[string]string)

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			issues = append(issues, CheckIssue{File: e.Name(), Message: fmt.Sprintf("read error: %v", err)})
			continue
		}
		var dict map[string]string
		if err := json.Unmarshal(raw, &dict); err != nil {
			issues = append(issues, CheckIssue{File: e.Name(), Message: fmt.Sprintf("invalid JSON: %v", err)})
			continue
		}
		parsed[e.Name()] = dict
	}

	refName := DefaultLocale + ".json"
	ref, ok := parsed[refName]
	if !ok {
		return append(issues, CheckIssue{File: refName, Message: "reference locale file is missing"}), nil
	}

	var names []string
	for name := range parsed {
		if name != refName {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	refKeys := make([]string, 0, len(ref))
	for k := range ref {
		refKeys = append(refKeys, k)
	}
	sort.Strings(refKeys)

	for _, name := range names {
		dict := parsed[name]
		for _, k := range refKeys {
			val, exists := dict[k]
			if !exists {
				issues = append(issues, CheckIssue{File: name, Key: k, Message: "missing key"})
				continue
			}
			refPH := extractPlaceholders(ref[k])
			valPH := extractPlaceholders(val)
			if strings.Join(refPH, ",") != strings.Join(valPH, ",") {
				issues = append(issues, CheckIssue{
					File:    name,
					Key:     k,
					Message: fmt.Sprintf("placeholder mismatch: expected %v, got %v", refPH, valPH),
				})
			}
		}

		var extraKeys []string
		for k := range dict {
			if _, exists := ref[k]; !exists {
				extraKeys = append(extraKeys, k)
			}
		}
		sort.Strings(extraKeys)
		for _, k := range extraKeys {
			issues = append(issues, CheckIssue{File: name, Key: k, Message: "extra key not in en.json"})
		}
	}

	return issues, nil
}
