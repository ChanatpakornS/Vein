package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigReadsNamedFiles(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "vein.yaml")
	envPath := filepath.Join(dir, "vein.env")
	if err := os.WriteFile(yamlPath, []byte("vein:\n  addr: \":9000\"\n  base_domain: yaml.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envPath, []byte("VEIN_BASE_DOMAIN=env.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"VEIN_CONFIG": yamlPath, "VEIN_ENV_FILE": envPath}
	getenv, err := loadConfig(func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if got := getenv("VEIN_ADDR"); got != ":9000" {
		t.Errorf("VEIN_ADDR = %q, want :9000 from the YAML file", got)
	}
	if got := getenv("VEIN_BASE_DOMAIN"); got != "env.example" {
		t.Errorf("VEIN_BASE_DOMAIN = %q, want env.example from the env file", got)
	}
}

func TestLoadConfigRefusesMissingNamedFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.yaml")
	for _, key := range []string{"VEIN_CONFIG", "VEIN_ENV_FILE"} {
		t.Run(key, func(t *testing.T) {
			env := map[string]string{key: missing}
			if _, err := loadConfig(func(k string) string { return env[k] }); err == nil {
				t.Errorf("loadConfig with %s naming a missing file succeeded", key)
			}
		})
	}
}

func TestLoadConfigSkipsMissingDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	getenv, err := loadConfig(func(string) string { return "" })
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if got := getenv("VEIN_ADDR"); got != "" {
		t.Errorf("VEIN_ADDR = %q, want unset", got)
	}
}
