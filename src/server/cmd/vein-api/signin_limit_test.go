package main

import (
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// AC-68: the limit per address, its window and the trusted proxies come
// from the server's settings, the YAML file included, with defaults high
// enough for a ward behind one address; a bad value stops serve, naming the
// variable and never quoting the value.
func TestAC68TheSignInLimitComesFromTheSettings(t *testing.T) {
	t.Run("AC-68/unset, 100 failed sign-ins in 15 minutes, and no proxy trusted", func(t *testing.T) {
		d, err := serverDeps(nil, envOf(nil))
		if err != nil || d.SignInLimit != 100 || d.SignInWindow != 15*time.Minute || d.TrustedProxies != nil {
			t.Errorf("serverDeps = limit %d, window %v, proxies %v, error %v; want 100, 15m, none",
				d.SignInLimit, d.SignInWindow, d.TrustedProxies, err)
		}
	})
	t.Run("AC-68/set in the YAML file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "vein.yaml")
		yaml := "vein:\n  signin:\n    address_limit: 300\n    address_window: 30m\n  trusted_proxies:\n    - 10.0.0.0/8\n    - 2001:db8::1\n"
		if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		getenv, err := loadConfig(envOf(map[string]string{"VEIN_CONFIG": path}))
		if err != nil {
			t.Fatal(err)
		}
		d, err := serverDeps(nil, getenv)
		want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("2001:db8::1/128")}
		if err != nil || d.SignInLimit != 300 || d.SignInWindow != 30*time.Minute || !slices.Equal(d.TrustedProxies, want) {
			t.Errorf("serverDeps = limit %d, window %v, proxies %v, error %v; want 300, 30m, %v",
				d.SignInLimit, d.SignInWindow, d.TrustedProxies, err, want)
		}
	})
	t.Run("AC-68/a bad value is refused by the variable's name", func(t *testing.T) {
		for _, tc := range []struct{ name, value string }{
			{"VEIN_SIGNIN_ADDRESS_LIMIT", "0"}, {"VEIN_SIGNIN_ADDRESS_LIMIT", "-5"}, {"VEIN_SIGNIN_ADDRESS_LIMIT", "1.5"},
			{"VEIN_SIGNIN_ADDRESS_LIMIT", "s3cret"}, {"VEIN_SIGNIN_ADDRESS_WINDOW", "30s"}, {"VEIN_SIGNIN_ADDRESS_WINDOW", "25h"},
			{"VEIN_SIGNIN_ADDRESS_WINDOW", "15"}, {"VEIN_SIGNIN_ADDRESS_WINDOW", "s3cret"}, {"VEIN_TRUSTED_PROXIES", "10.0.0.1,s3cret"},
		} {
			_, err := serverDeps(nil, envOf(map[string]string{tc.name: tc.value}))
			if err == nil || !strings.HasPrefix(err.Error(), tc.name) || strings.Contains(err.Error(), "s3cret") {
				t.Errorf("%s=%s: serverDeps = %v, want an error naming the variable, never quoting the value", tc.name, tc.value, err)
			}
		}
	})
}
