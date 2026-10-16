package logging_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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

// snakeCase is the form of every key a log call writes as a string.
var snakeCase = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

// TestLogCallsHaveFixedMessagesAndSnakeCaseKeys keeps each line one stable
// thing a search can find and count: its message is a string literal, with
// no value formatted into it, and every key written as a string is
// snake_case. An argument that is not a string literal is taken for a
// slog.Attr, such as one of this package's helpers.
func TestLogCallsHaveFixedMessagesAndSnakeCaseKeys(t *testing.T) {
	// Where each function's key-value arguments start: after ctx and msg,
	// and after err for Error.
	first := map[string]int{"Debug": 2, "Info": 2, "Warn": 2, "Error": 3}
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			start, known := first[sel.Sel.Name]
			if !ok || pkg.Name != "logging" || !known || len(call.Args) < 2 {
				return true
			}
			at := fset.Position(call.Pos())
			if lit, ok := call.Args[1].(*ast.BasicLit); !ok || lit.Kind != token.STRING {
				t.Errorf("%s: the message is not a string literal", at)
			}
			for i := start; i < len(call.Args); i++ {
				lit, ok := call.Args[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue // a slog.Attr
				}
				if key, _ := strconv.Unquote(lit.Value); !snakeCase.MatchString(key) {
					t.Errorf("%s: key %q is not snake_case", at, key)
				}
				i++ // its value
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
