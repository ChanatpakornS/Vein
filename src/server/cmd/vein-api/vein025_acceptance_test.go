package main

// QA acceptance tests for VEIN-025: startup refuses a directory that is not
// a build of the app, and the Next dev proxy is refused beside VEIN_WEB_DIR
// or with any base domain but localhost.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVEIN025StartupRefusesABadAppSetting(t *testing.T) {
	write := func(t *testing.T, names ...string) string {
		t.Helper()
		dir := t.TempDir()
		for _, n := range names {
			p := filepath.Join(dir, filepath.FromSlash(n))
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("<!DOCTYPE html>"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	build := write(t, "index.html", "404.html")
	dev := "http://127.0.0.1:3000"
	for _, tc := range []struct {
		name   string
		env    map[string]string
		web    bool
		refuse string
	}{
		{"a build", map[string]string{"VEIN_WEB_DIR": build}, true, ""},
		{"a build named with spaces around it", map[string]string{"VEIN_WEB_DIR": "  " + build + " "}, true, ""},
		{"a directory that does not exist", map[string]string{"VEIN_WEB_DIR": filepath.Join(build, "missing")}, false, "VEIN_WEB_DIR"},
		{"a file, not a directory", map[string]string{"VEIN_WEB_DIR": filepath.Join(build, "index.html")}, false, "VEIN_WEB_DIR"},
		{"a build with no 404 page", map[string]string{"VEIN_WEB_DIR": write(t, "index.html")}, false, "404.html"},
		{"a build with no home page", map[string]string{"VEIN_WEB_DIR": write(t, "404.html")}, false, "index.html"},
		{"the pages one directory down", map[string]string{"VEIN_WEB_DIR": write(t, "out/index.html", "out/404.html")}, false, "index.html"},
		{"the dev proxy beside a build", map[string]string{"VEIN_WEB_DIR": build, "VEIN_WEB_DEV_URL": dev}, false, "not both"},
		{"the dev proxy beside a broken build", map[string]string{"VEIN_WEB_DIR": t.TempDir(), "VEIN_WEB_DEV_URL": dev}, false, "not both"},
		{"the dev proxy on localhost", map[string]string{"VEIN_WEB_DEV_URL": dev, "VEIN_BASE_DOMAIN": "localhost"}, true, ""},
		{"the dev proxy on LOCALHOST.", map[string]string{"VEIN_WEB_DEV_URL": dev, "VEIN_BASE_DOMAIN": "LOCALHOST."}, true, ""},
		{"the dev proxy off localhost", map[string]string{"VEIN_WEB_DEV_URL": dev, "VEIN_BASE_DOMAIN": "vein.example"}, false, "development only"},
		{"the dev proxy under localhost", map[string]string{"VEIN_WEB_DEV_URL": dev, "VEIN_BASE_DOMAIN": "app.localhost"}, false, "development only"},
		{"the dev proxy with credentials", map[string]string{"VEIN_WEB_DEV_URL": "http://u:p@127.0.0.1:3000"}, false, "VEIN_WEB_DEV_URL"},
		{"the dev proxy with a query", map[string]string{"VEIN_WEB_DEV_URL": "http://127.0.0.1:3000/?x=1"}, false, "VEIN_WEB_DEV_URL"},
		{"the dev proxy over another scheme", map[string]string{"VEIN_WEB_DEV_URL": "file:///tmp"}, false, "VEIN_WEB_DEV_URL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := serverDeps(nil, envOf(tc.env))
			switch {
			case tc.refuse != "" && (err == nil || !strings.Contains(err.Error(), tc.refuse)):
				t.Errorf("serverDeps = %v, want an error naming %q", err, tc.refuse)
			case tc.refuse != "" && d.Web != nil:
				t.Errorf("serverDeps refused but returned an app")
			case tc.refuse == "" && (err != nil || (d.Web != nil) != tc.web):
				t.Errorf("serverDeps = app %v, %v; want an app: %v", d.Web != nil, err, tc.web)
			}
		})
	}
}
