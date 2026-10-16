package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
)

// capture returns a context whose lines go, as JSON at level DEBUG with
// extra redacted keys, to a buffer, and a function that decodes them.
func capture(t *testing.T, extra ...string) (context.Context, func() []map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	l, err := logging.New(&buf, logging.Options{Format: "json", Level: slog.LevelDebug, RedactKeys: extra})
	if err != nil {
		t.Fatal(err)
	}
	return logging.WithLogger(context.Background(), l), func() []map[string]any {
		t.Helper()
		var lines []map[string]any
		for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			if line == "" {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(line), &m); err != nil {
				t.Fatalf("line %q is not JSON: %v", line, err)
			}
			lines = append(lines, m)
		}
		return lines
	}
}

func TestLevels(t *testing.T) {
	tests := []struct {
		name  string
		log   func(ctx context.Context)
		level string
	}{
		{"debug", func(ctx context.Context) { logging.Debug(ctx, "m", "k", 1) }, "DEBUG"},
		{"info", func(ctx context.Context) { logging.Info(ctx, "m", "k", 1) }, "INFO"},
		{"warn", func(ctx context.Context) { logging.Warn(ctx, "m", "k", 1) }, "WARN"},
		{"error", func(ctx context.Context) { logging.Error(ctx, "m", errors.New("boom"), "k", 1) }, "ERROR"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx, lines := capture(t)
			tc.log(ctx)
			got := lines()
			if len(got) != 1 {
				t.Fatalf("lines = %d, want 1", len(got))
			}
			if got[0]["level"] != tc.level || got[0]["msg"] != "m" || got[0]["k"] != float64(1) {
				t.Errorf("line = %v", got[0])
			}
		})
	}
}

func TestErrorKey(t *testing.T) {
	t.Run("an error is logged under err", func(t *testing.T) {
		ctx, lines := capture(t)
		logging.Error(ctx, "m", errors.New("boom"))
		if got := lines()[0]["err"]; got != "boom" {
			t.Errorf("err = %v, want boom", got)
		}
	})
	t.Run("a nil error leaves err out", func(t *testing.T) {
		ctx, lines := capture(t)
		logging.Error(ctx, "m", nil)
		if _, ok := lines()[0]["err"]; ok {
			t.Error("err is logged for a nil error")
		}
	})
}

func TestLevelFilters(t *testing.T) {
	var buf bytes.Buffer
	l, err := logging.New(&buf, logging.Options{Level: slog.LevelWarn})
	if err != nil {
		t.Fatal(err)
	}
	ctx := logging.WithLogger(context.Background(), l)
	logging.Info(ctx, "hidden")
	logging.Warn(ctx, "shown")
	if out := buf.String(); strings.Contains(out, "hidden") || !strings.Contains(out, "shown") {
		t.Errorf("output = %q, want only the WARN line", out)
	}
}

func TestScopeFields(t *testing.T) {
	t.Run("Set reaches a context taken before it", func(t *testing.T) {
		ctx, lines := capture(t)
		ctx = logging.Scope(ctx)
		early := context.WithoutCancel(ctx)
		logging.Set(ctx, "user", "u1", "correlation_id", "s1")
		logging.Info(early, "m")
		got := lines()[0]
		if got["user"] != "u1" || got["correlation_id"] != "s1" {
			t.Errorf("line = %v", got)
		}
	})
	t.Run("Set replaces a field of the same key", func(t *testing.T) {
		ctx, lines := capture(t)
		ctx = logging.Scope(ctx)
		logging.Set(ctx, "org", "a")
		logging.Set(ctx, "org", "b")
		logging.Info(ctx, "m")
		if got := lines()[0]["org"]; got != "b" {
			t.Errorf("org = %v, want b", got)
		}
	})
	t.Run("With adds to a child, not the parent", func(t *testing.T) {
		ctx, lines := capture(t)
		ctx = logging.With(ctx, "request_id", "r1")
		child := logging.With(ctx, "job", "sweep")
		logging.Info(child, "child")
		logging.Info(ctx, "parent")
		got := lines()
		if got[0]["request_id"] != "r1" || got[0]["job"] != "sweep" {
			t.Errorf("child line = %v", got[0])
		}
		if _, ok := got[1]["job"]; ok {
			t.Errorf("parent line = %v, want no job", got[1])
		}
	})
	t.Run("Set without a scope does nothing", func(t *testing.T) {
		ctx, lines := capture(t)
		logging.Set(ctx, "user", "u1")
		logging.Info(ctx, "m")
		if _, ok := lines()[0]["user"]; ok {
			t.Error("user logged without a scope")
		}
	})
	t.Run("Set and logging race-free", func(t *testing.T) {
		ctx, _ := capture(t)
		ctx = logging.Scope(ctx)
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				logging.Set(ctx, "user", "u1")
				logging.Info(ctx, "m")
			})
		}
		wg.Wait()
	})
}

// person is a domain type that chooses what of it is logged.
type person struct{ id, phone string }

func (p person) LogValue() slog.Value { return slog.GroupValue(slog.String("id", p.id)) }

func TestSensitiveDataNeverLogged(t *testing.T) {
	const secret = "s3cr3t-value"
	tests := []struct {
		name  string
		extra []string
		log   func(ctx context.Context)
		want  string
	}{
		{"Secret", nil, func(ctx context.Context) { logging.Info(ctx, "m", "anything", logging.Secret(secret)) }, logging.Redacted},
		{"PII", nil, func(ctx context.Context) { logging.Info(ctx, "m", "anything", logging.PII(secret)) }, logging.Omitted},
		{"a default denylist key", nil, func(ctx context.Context) { logging.Info(ctx, "m", "password", secret) }, logging.Redacted},
		{"a key differing in case and separators", nil, func(ctx context.Context) { logging.Info(ctx, "m", "LINE_user-ID", secret) }, logging.Redacted},
		{"a key inside a group", nil, func(ctx context.Context) { logging.Info(ctx, "m", slog.Group("caller", "token", secret)) }, logging.Redacted},
		{"a configured key", []string{"national_id"}, func(ctx context.Context) { logging.Info(ctx, "m", "nationalId", secret) }, logging.Redacted},
		{"a scope field on the denylist", nil, func(ctx context.Context) { logging.Info(logging.With(ctx, "cookie", secret), "m") }, logging.Redacted},
		{"a LogValuer's hidden field", nil, func(ctx context.Context) { logging.Info(ctx, "m", "person", person{id: "p1", phone: secret}) }, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			l, err := logging.New(&buf, logging.Options{Format: "json", RedactKeys: tc.extra})
			if err != nil {
				t.Fatal(err)
			}
			tc.log(logging.WithLogger(context.Background(), l))
			out := buf.String()
			if strings.Contains(out, secret) {
				t.Errorf("output %q holds the secret", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("output %q lacks %q", out, tc.want)
			}
		})
	}
}

func TestNewRefusesUnknownFormat(t *testing.T) {
	if _, err := logging.New(&bytes.Buffer{}, logging.Options{Format: "xml"}); err == nil {
		t.Error("New accepted format xml")
	}
}

func TestParseLevel(t *testing.T) {
	tests := []struct {
		in   string
		want slog.Level
		ok   bool
	}{
		{"", slog.LevelInfo, true},
		{"debug", slog.LevelDebug, true},
		{" INFO ", slog.LevelInfo, true},
		{"warn", slog.LevelWarn, true},
		{"Error", slog.LevelError, true},
		{"verbose", 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, err := logging.ParseLevel(tc.in)
			if tc.ok != (err == nil) || got != tc.want {
				t.Errorf("ParseLevel(%q) = %v, %v", tc.in, got, err)
			}
		})
	}
}

func TestSplitKeys(t *testing.T) {
	got := logging.SplitKeys(" phone, ,line_user_id,")
	if strings.Join(got, "|") != "phone|line_user_id" {
		t.Errorf("SplitKeys = %q", got)
	}
}

func TestNewRequestID(t *testing.T) {
	uuid7 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	a, b := logging.NewRequestID(), logging.NewRequestID()
	if !uuid7.MatchString(a) {
		t.Errorf("request ID %q is not a UUIDv7", a)
	}
	if a == b {
		t.Error("two request IDs are equal")
	}
}
