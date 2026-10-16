package logging_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// direct matches a log call that bypasses this package: slog's own functions
// or a *slog.Logger's methods, and the standard log package's.
var direct = regexp.MustCompile(`\b(slog|log|logger)\.(Debug|Info|Warn|Error|Log|LogAttrs)(Context)?\(|\blog\.(Print|Fatal|Panic)(f|ln)?\(|"log"`)

// TestServerCodeLogsThroughThisPackage keeps every log line going through
// Debug, Info, Warn and Error, so each carries its request's fields and
// passes the denylist. Tests may log as they like.
func TestServerCodeLogsThroughThisPackage(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == filepath.Join(root, "internal", "logging") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "//") {
				continue
			}
			if direct.MatchString(line) {
				t.Errorf("%s:%d logs without package logging: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
