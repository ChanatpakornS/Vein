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
// in its text files (src/web/src/lib/i18n). Every code the API's handlers and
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
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "lib", "i18n", lng+".json"))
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

// The roster import lists each cell it leaves out by a problem code, which
// the app shows from roster.problems.<code> (AC-13). Every code rosterimport
// and the import's overlap check can answer with is in the API's
// RosterProblem enum, and has a text in Thai and in English.
func TestAC13EveryRosterProblemCodeHasATextInBothLanguages(t *testing.T) {
	codes := map[string]bool{}
	collect := func(pattern, glob string) {
		t.Helper()
		files, err := filepath.Glob(glob)
		if err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(pattern)
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range re.FindAllSubmatch(src, -1) {
				codes[string(m[1])] = true
			}
		}
	}
	collect(`"([a-z]+(?:_[a-z]+)+)"`, filepath.Join("..", "rosterimport", "*.go"))
	collect(`\.Problem\("([a-z_]+)"\)`, "*.go")
	if len(codes) < 11 {
		t.Fatalf("found %d roster problem codes; the patterns no longer match how problems are written", len(codes))
	}

	raw, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Components struct {
			Schemas struct {
				RosterProblem struct {
					Properties struct {
						Code struct {
							Enum []string `json:"enum"`
						} `json:"code"`
					} `json:"properties"`
				} `json:"RosterProblem"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}
	enum := map[string]bool{}
	for _, c := range spec.Components.Schemas.RosterProblem.Properties.Code.Enum {
		enum[c] = true
	}
	sorted := make([]string, 0, len(codes))
	for c := range codes {
		sorted = append(sorted, c)
		if !enum[c] {
			t.Errorf("openapi.json's RosterProblem has no code %s", c)
		}
	}
	for c := range enum {
		if !codes[c] {
			sorted = append(sorted, c)
		}
	}
	sort.Strings(sorted)

	for _, lng := range []string{"th", "en"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "lib", "i18n", lng+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var texts struct {
			Roster struct {
				Problems map[string]string `json:"problems"`
			} `json:"roster"`
		}
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatalf("%s.json: %v", lng, err)
		}
		for _, c := range append(sorted, "other") {
			if strings.TrimSpace(texts.Roster.Problems[c]) == "" {
				t.Errorf("%s.json has no roster.problems.%s", lng, c)
			}
		}
	}
}
