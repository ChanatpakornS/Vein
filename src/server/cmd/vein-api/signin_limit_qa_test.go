package main

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestAC68QATheSignInSettingsAtTheirLimits: the exact bounds the settings
// name are accepted, the values just past them refused by name, and the
// trusted proxies read from the environment's comma-separated list.
func TestAC68QATheSignInSettingsAtTheirLimits(t *testing.T) {
	t.Run("AC-68/the lowest limit and the window's bounds are accepted", func(t *testing.T) {
		for _, tc := range []struct {
			limit, window string
			wantLimit     int
			wantWindow    time.Duration
		}{
			{"1", "1m", 1, time.Minute},
			{" 250 ", "24h", 250, 24 * time.Hour},
			{"100000", "15m", 100000, 15 * time.Minute},
		} {
			d, err := serverDeps(nil, envOf(map[string]string{
				"VEIN_SIGNIN_ADDRESS_LIMIT": tc.limit, "VEIN_SIGNIN_ADDRESS_WINDOW": tc.window,
			}))
			if err != nil || d.SignInLimit != tc.wantLimit || d.SignInWindow != tc.wantWindow {
				t.Errorf("limit %q window %q: serverDeps = %d, %v, %v; want %d, %v",
					tc.limit, tc.window, d.SignInLimit, d.SignInWindow, err, tc.wantLimit, tc.wantWindow)
			}
		}
	})
	t.Run("AC-68/just past the window's bounds is refused by name", func(t *testing.T) {
		for _, v := range []string{"59s", "24h0m1s", "0", "-15m"} {
			_, err := serverDeps(nil, envOf(map[string]string{"VEIN_SIGNIN_ADDRESS_WINDOW": v}))
			if err == nil || !strings.HasPrefix(err.Error(), "VEIN_SIGNIN_ADDRESS_WINDOW") {
				t.Errorf("window %q: serverDeps = %v, want an error naming VEIN_SIGNIN_ADDRESS_WINDOW", v, err)
			}
		}
	})
	t.Run("AC-68/trusted proxies from the environment, comma-separated", func(t *testing.T) {
		d, err := serverDeps(nil, envOf(map[string]string{"VEIN_TRUSTED_PROXIES": "10.0.0.0/8, 192.0.2.1"}))
		want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.1/32")}
		if err != nil || !slices.Equal(d.TrustedProxies, want) {
			t.Errorf("serverDeps = proxies %v, error %v; want %v", d.TrustedProxies, err, want)
		}
	})
	t.Run("AC-68/a bad proxy is refused by name, never quoting it", func(t *testing.T) {
		_, err := serverDeps(nil, envOf(map[string]string{"VEIN_TRUSTED_PROXIES": "10.0.0.1,hunter2-secret"}))
		if err == nil || !strings.HasPrefix(err.Error(), "VEIN_TRUSTED_PROXIES") || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("serverDeps = %v, want an error naming VEIN_TRUSTED_PROXIES, never the value", err)
		}
	})
}
