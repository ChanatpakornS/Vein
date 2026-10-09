package httpapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The app shows every refusal in the reader's language, from error.<code>
// in its text files (src/web/src/i18n). Every code the API's handlers and
// errors.go can answer with is there, in Thai and in English.
func TestEveryErrorCodeHasATextInBothLanguages(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	literal := regexp.MustCompile(`code:\s*"([a-z_]+)"`)
	codes := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range literal.FindAllSubmatch(src, -1) {
			codes[string(m[1])] = true
		}
	}
	if len(codes) < 40 {
		t.Fatalf("found %d error codes in the package; the pattern no longer matches how errors are written", len(codes))
	}
	sorted := make([]string, 0, len(codes))
	for c := range codes {
		sorted = append(sorted, c)
	}
	sort.Strings(sorted)
	for _, lng := range []string{"th", "en"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "i18n", lng+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var texts struct {
			Error map[string]string `json:"error"`
		}
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatalf("%s.json: %v", lng, err)
		}
		for _, c := range sorted {
			if strings.TrimSpace(texts.Error[c]) == "" {
				t.Errorf("%s.json has no error.%s", lng, c)
			}
		}
	}
}
