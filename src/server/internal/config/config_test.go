package config_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/config"
)

func TestEnvName(t *testing.T) {
	tests := []struct {
		path, want string
	}{
		{"foo:bar:test", "FOO_BAR_TEST"},
		{"vein:addr", "VEIN_ADDR"},
		{"vein:line-push", "VEIN_LINE_PUSH"},
		{"vein:tls.cache_dir", "VEIN_TLS_CACHE_DIR"},
	}
	for _, tt := range tests {
		if got := config.EnvName(tt.path); got != tt.want {
			t.Errorf("EnvName(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestParseYAML(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want config.Values
	}{
		{
			name: "flat colon keys",
			doc:  "foo:bar:test: value-here\nvein:addr: \":8080\"\n",
			want: config.Values{"FOO_BAR_TEST": "value-here", "VEIN_ADDR": ":8080"},
		},
		{
			name: "nested keys join with colons",
			doc:  "vein:\n  base_domain: example.com\n  line:\n    push: on\n",
			want: config.Values{"VEIN_BASE_DOMAIN": "example.com", "VEIN_LINE_PUSH": "on"},
		},
		{
			name: "flat and nested mix",
			doc:  "vein:\n  notify:interval: 30s\n",
			want: config.Values{"VEIN_NOTIFY_INTERVAL": "30s"},
		},
		{
			name: "values kept as written",
			doc:  "a: 0\nb: true\nc: 1.50\nd: 'quoted # not a comment'\n",
			want: config.Values{"A": "0", "B": "true", "C": "1.50", "D": "quoted # not a comment"},
		},
		{
			name: "null left unset",
			doc:  "a:\nb: ~\nc: x\n",
			want: config.Values{"C": "x"},
		},
		{
			name: "list joined with commas",
			doc:  "vein:\n  log_redact_keys:\n    - phone\n    - line_user_id\n",
			want: config.Values{"VEIN_LOG_REDACT_KEYS": "phone,line_user_id"},
		},
		{
			name: "flow list",
			doc:  "vein:log_redact_keys: [phone, national_id]\n",
			want: config.Values{"VEIN_LOG_REDACT_KEYS": "phone,national_id"},
		},
		{
			name: "empty list",
			doc:  "a: []\n",
			want: config.Values{"A": ""},
		},
		{
			name: "empty document",
			doc:  "# nothing yet\n",
			want: config.Values{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.ParseYAML([]byte(tt.doc))
			if err != nil {
				t.Fatalf("ParseYAML: %v", err)
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("ParseYAML = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseYAMLRefuses(t *testing.T) {
	tests := []struct {
		name, doc, wantErr string
	}{
		{"two keys name one setting", "foo:bar: 1\nfoo:\n  bar: 2\n", "foo:bar and foo:bar both set FOO_BAR"},
		{"dash and underscore collide", "a-b: 1\na_b: 2\n", "a-b and a_b both set A_B"},
		{"list of lists", "a:\n  - [1, 2]\n", "each item of a must be a single value"},
		{"list with a mapping", "a:\n  - b: 1\n", "each item of a must be a single value"},
		{"list with a null item", "a:\n  - ~\n", "each item of a must be a single value"},
		{"list item with a comma", "a:\n  - \"x,y\"\n", "an item of a must not hold a comma"},
		{"top level list", "- a\n", "must be a mapping"},
		{"invalid yaml", "a: [\n", "yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.ParseYAML([]byte(tt.doc))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ParseYAML error = %v, want one containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestParseEnv(t *testing.T) {
	doc := `# comment

FOO_BAR_TEST=from-env
export VEIN_ADDR=:9090
SINGLE='a b # c'
DOUBLE="tab\there"
SPACED = padded
EMPTY=
`
	got, err := config.ParseEnv([]byte(doc))
	if err != nil {
		t.Fatalf("ParseEnv: %v", err)
	}
	want := config.Values{
		"FOO_BAR_TEST": "from-env",
		"VEIN_ADDR":    ":9090",
		"SINGLE":       "a b # c",
		"DOUBLE":       "tab\there",
		"SPACED":       "padded",
		"EMPTY":        "",
	}
	if !maps.Equal(got, want) {
		t.Errorf("ParseEnv = %v, want %v", got, want)
	}
}

func TestParseEnvRefuses(t *testing.T) {
	tests := []struct {
		name, doc, wantErr string
	}{
		{"no equals sign", "JUSTANAME\n", "line 1: want NAME=value"},
		{"invalid name", "\n1ABC=x\n", "line 2: want NAME=value"},
		{"bad escape hides the value", "SECRET=\"p\\qw\"\n", "SECRET has an invalid double-quoted value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.ParseEnv([]byte(tt.doc))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ParseEnv error = %v, want one containing %q", err, tt.wantErr)
			}
			if strings.Contains(err.Error(), "qw") {
				t.Errorf("error %q shows the value", err)
			}
		})
	}
}

func TestLoadPrecedence(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "config.yaml")
	envPath := filepath.Join(dir, ".env")
	write(t, yamlPath, "foo:bar:test: from-yaml\nvein:\n  addr: \":8080\"\n  base_domain: yaml.example\n  log_format: text\n")
	write(t, envPath, "FOO_BAR_TEST=from-env-file\nVEIN_BASE_DOMAIN=\nVEIN_LOG_FORMAT=json\n")

	v, err := config.Load(yamlPath, true, envPath, true)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	process := map[string]string{"VEIN_LOG_FORMAT": "from-process", "VEIN_ADDR": ""}
	getenv := v.Getenv(func(k string) string { return process[k] })

	tests := []struct {
		name, key, want string
	}{
		{"env file overrides yaml", "FOO_BAR_TEST", "from-env-file"},
		{"process overrides env file", "VEIN_LOG_FORMAT", "from-process"},
		{"empty process value keeps yaml", "VEIN_ADDR", ":8080"},
		{"empty env file value keeps yaml", "VEIN_BASE_DOMAIN", "yaml.example"},
		{"unset everywhere", "VEIN_NOPE", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := getenv(tt.key); got != tt.want {
				t.Errorf("getenv(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestLoadMissingFiles(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	if v, err := config.Load(missing, false, missing, false); err != nil || len(v) != 0 {
		t.Errorf("Load of optional missing files = %v, %v; want empty, nil", v, err)
	}
	if _, err := config.Load(missing, true, "", false); err == nil {
		t.Error("Load of a required missing YAML file succeeded")
	}
	if _, err := config.Load("", false, missing, true); err == nil {
		t.Error("Load of a required missing env file succeeded")
	}
}

func TestLoadNamesTheBadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	write(t, path, "a:\n  - [1]\n")
	_, err := config.Load(path, true, "", false)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("Load error = %v, want one naming %s", err, path)
	}
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
