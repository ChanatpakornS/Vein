package datefmt_test

import (
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/datefmt"
)

// AC-11: Thai dates carry the Buddhist-era year; English ones the Gregorian.
func TestAC11DatesInThaiAndEnglish(t *testing.T) {
	for _, c := range []struct{ date, lang, want string }{
		{"2026-11-12", "th", "12 พ.ย. 2569"}, {"2026-01-01", "th", "1 ม.ค. 2569"}, {"2026-11-12", "en", "12 Nov 2026"},
		{"not a date", "th", "not a date"},
	} {
		if got := datefmt.Date(c.date, c.lang); got != c.want {
			t.Errorf("AC-11: Date(%q, %s) = %q, want %q", c.date, c.lang, got, c.want)
		}
	}
	for _, c := range []struct{ month, lang, want string }{
		{"2026-12", "th", "ธันวาคม 2569"}, {"2026-12", "en", "December 2026"}, {"2026-13", "th", "2026-13"},
	} {
		if got := datefmt.Month(c.month, c.lang); got != c.want {
			t.Errorf("AC-11: Month(%q, %s) = %q, want %q", c.month, c.lang, got, c.want)
		}
	}
}
