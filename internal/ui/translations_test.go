package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	localized = regexp.MustCompile(`lang\.(?:L|LocalizePlural)\("((?:[^"\\]|\\.)*)"`)
	constText = regexp.MustCompile(`(?m)^\s*(?:source\w+|modePostmanLabel|cert(?:LocalCA|Own))\s*=\s*"([^"]+)"`)
)

// TestTranslations checks that every text the UI localizes has a Ukrainian and a Russian
// translation, and that the translations translate nothing else.
func TestTranslations(t *testing.T) {
	keys := map[string]bool{}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range localized.FindAllStringSubmatch(string(src), -1) {
			k, err := strconv.Unquote(`"` + m[1] + `"`)
			if err != nil {
				t.Fatal(err)
			}
			keys[k] = true
		}
		for _, m := range constText.FindAllStringSubmatch(string(src), -1) {
			keys[m[1]] = true
		}
	}
	if len(keys) < 80 {
		t.Fatalf("found %d texts", len(keys))
	}
	for _, lang := range []string{"uk", "ru"} {
		data, err := os.ReadFile("translations/studio." + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var tr map[string]any
		if err := json.Unmarshal(data, &tr); err != nil {
			t.Fatal(lang, err)
		}
		for k := range keys {
			v, ok := tr[k]
			if !ok {
				t.Errorf("%s: no translation of %q", lang, k)
				continue
			}
			if plural, ok := v.(map[string]any); ok {
				for _, form := range []string{"one", "few", "many", "other"} {
					if s, _ := plural[form].(string); !strings.Contains(s, "{{.Count}}") {
						t.Errorf("%s: %q has no %s form with {{.Count}}", lang, k, form)
					}
				}
			}
		}
		for k := range tr {
			if !keys[k] {
				t.Errorf("%s: %q is not used", lang, k)
			}
		}
	}
}
