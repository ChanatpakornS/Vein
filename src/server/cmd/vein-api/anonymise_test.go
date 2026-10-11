package main

import (
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
)

// AC-61: serve anonymises the staff deactivated a year ago every
// VEIN_ANONYMISE_INTERVAL, hourly unless set.
func TestAC61AnonymiseIntervalIsReadFromVEIN_ANONYMISE_INTERVAL(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        time.Duration
	}{
		{"AC-61/unset, every hour", "", pdpa.Every},
		{"AC-61/0 turns the anonymiser off", "0", 0},
		{"AC-61/a duration", "15m", 15 * time.Minute},
		{"AC-61/one second, the shortest", "1s", time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := anonymiseInterval(func(string) string { return tc.value })
			if err != nil || got != tc.want {
				t.Errorf("anonymiseInterval(%q) = %v, %v; want %v", tc.value, got, err, tc.want)
			}
		})
	}
	for _, bad := range []string{"yearly", "-1h", "60", "1ns", "999ms"} {
		t.Run("AC-61/refuses "+bad, func(t *testing.T) {
			if _, err := anonymiseInterval(func(string) string { return bad }); err == nil ||
				!strings.Contains(err.Error(), "VEIN_ANONYMISE_INTERVAL") {
				t.Errorf("anonymiseInterval(%q) = %v, want an error naming VEIN_ANONYMISE_INTERVAL", bad, err)
			}
		})
	}
	for _, bad := range []string{"yearly", "1ns"} {
		t.Run("AC-61/serve refuses "+bad+" at startup", func(t *testing.T) {
			err := serveRefused(t, envOf(map[string]string{
				"VEIN_DATABASE_URL":       "postgres://nobody@127.0.0.1:1/none",
				"VEIN_ADDR":               "127.0.0.1:0",
				"VEIN_ANONYMISE_INTERVAL": bad,
			}))
			if err == nil || !strings.Contains(err.Error(), "VEIN_ANONYMISE_INTERVAL") {
				t.Errorf("serve = %v, want an error naming VEIN_ANONYMISE_INTERVAL", err)
			}
		})
	}
}
