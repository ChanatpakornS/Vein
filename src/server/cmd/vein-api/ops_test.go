package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestVersionPrintsTheBuildsVersion(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "v0.6.0-3-gabc1234"
	var out bytes.Buffer
	if err := printVersion(&out); err != nil || out.String() != "vein-api v0.6.0-3-gabc1234\n" {
		t.Errorf("printVersion = %q, %v; want the version line", out.String(), err)
	}
	if err := runBounded(t, []string{"version", "now"}, noEnv(t)); err == nil ||
		err.Error() != "version: argument 2 is unexpected; version takes no arguments" {
		t.Errorf("run(version now) = %v, want the extra argument refused", err)
	}
}

func TestTheLogFormatIsTextOrJSON(t *testing.T) {
	for _, tc := range []struct{ format, want string }{
		{"", "level=INFO msg=hello n=1\n"},
		{"text", "level=INFO msg=hello n=1\n"},
		{"json", `{"level":"INFO","msg":"hello","n":1}` + "\n"},
	} {
		var out bytes.Buffer
		logger, err := newLogger(envOf(map[string]string{"VEIN_LOG_FORMAT": tc.format}), &out)
		if err != nil {
			t.Fatalf("VEIN_LOG_FORMAT=%q: %v", tc.format, err)
		}
		logger.Info("hello", "n", 1)
		got := out.String()
		if tc.format == "json" {
			var line map[string]any
			if err := json.Unmarshal([]byte(got), &line); err != nil {
				t.Fatalf("json line %q: %v", got, err)
			}
			delete(line, "time")
			b, _ := json.Marshal(line) // a map of plain values always marshals
			got = string(b) + "\n"
		} else {
			_, got, _ = strings.Cut(got, " ") // drop time=…
		}
		if got != tc.want {
			t.Errorf("VEIN_LOG_FORMAT=%q logs %q, want %q", tc.format, got, tc.want)
		}
	}
	if _, err := newLogger(envOf(map[string]string{"VEIN_LOG_FORMAT": "xml"}), &bytes.Buffer{}); err == nil {
		t.Error(`VEIN_LOG_FORMAT=xml was accepted`)
	}
}

func TestTheLogLevelAndRedactKeysAreSettings(t *testing.T) {
	var out bytes.Buffer
	logger, err := newLogger(envOf(map[string]string{
		"VEIN_LOG_LEVEL":       "warn",
		"VEIN_LOG_REDACT_KEYS": "national_id, ward",
	}), &out)
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("hidden")
	logger.Warn("shown", "national_id", "1234", "ward", "icu", "password", "pw")
	got := out.String()
	if strings.Contains(got, "hidden") || !strings.Contains(got, "shown") {
		t.Errorf("VEIN_LOG_LEVEL=warn logs %q, want only the WARN line", got)
	}
	for _, leaked := range []string{"1234", "icu", "pw"} {
		if strings.Contains(got, leaked) {
			t.Errorf("logs %q hold the redacted value %q", got, leaked)
		}
	}
	if _, err := newLogger(envOf(map[string]string{"VEIN_LOG_LEVEL": "verbose"}), &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "VEIN_LOG_LEVEL") {
		t.Errorf("VEIN_LOG_LEVEL=verbose: err = %v, want it refused", err)
	}
}

// In JSON mode, the error main exits on is one JSON object at level ERROR,
// like every other line, and does not show the database URL or password.
func TestAFailedServeInJSONModeLogsItsFatalErrorAsOneJSONObject(t *testing.T) {
	const password = "s3cretpw"
	stdout, stderr, code := runVein064Process(t, nil, map[string]string{
		"VEIN_LOG_FORMAT":   "json",
		"VEIN_DATABASE_URL": "postgres://vein:" + password + "@127.0.0.1:1/vein?connect_timeout=5",
		"VEIN_ADDR":         "127.0.0.1:0",
	})
	if code != 1 || stdout != "" {
		t.Errorf("exit %d, stdout %q; want exit 1, no stdout", code, stdout)
	}
	if strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
		t.Fatalf("stderr = %q, want one line", stderr)
	}
	var line map[string]any
	if err := json.Unmarshal([]byte(stderr), &line); err != nil {
		t.Fatalf("stderr %q is not a JSON object: %v", stderr, err)
	}
	if line["level"] != "ERROR" || line["msg"] != "vein-api: exiting" {
		t.Errorf("fatal line = %v, want level ERROR, msg %q", line, "vein-api: exiting")
	}
	if e, _ := line["err"].(string); e == "" {
		t.Errorf("fatal line = %v, want the error in err", line)
	}
	if strings.Contains(stderr, password) || strings.Contains(stderr, "postgres://") {
		t.Errorf("fatal line shows the database URL or password: %q", stderr)
	}
}
