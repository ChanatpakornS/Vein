package names_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/names"
)

// invisibleSpaces are the characters beyond ASCII whitespace that the name
// checks of the migrations set aside as blank.
var invisibleSpaces = []rune{
	0x0085, 0x00A0, 0x1680, 0x180E,
	0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A, 0x200B,
	0x2028, 0x2029, 0x202F, 0x205F, 0x2060, 0x3000, 0xFEFF,
}

func TestCleanTrimsBlankCharactersFromTheEnds(t *testing.T) {
	tests := map[string]struct{ in, want string }{
		"ASCII whitespace":           {" \t\nWard 5A\r\v\f", "Ward 5A"},
		"invisible spaces":           {"\u200b\u00a0Siam\u00a0Hospital\u3000\ufeff\n", "Siam\u00a0Hospital"},
		"every invisible space":      {string(invisibleSpaces) + "RN" + string(invisibleSpaces), "RN"},
		"a Thai name":                {" พยาบาลวิชาชีพ ", "พยาบาลวิชาชีพ"},
		"inner spaces are kept":      {"Senior  RN", "Senior  RN"},
		"of the maximum length":      {strings.Repeat("ก", names.MaxLength), strings.Repeat("ก", names.MaxLength)},
		"the maximum once trimmed":   {"\u00a0" + strings.Repeat("a", names.MaxLength) + " ", strings.Repeat("a", names.MaxLength)},
		"four-byte characters count": {strings.Repeat("\U0001F600", names.MaxLength), strings.Repeat("\U0001F600", names.MaxLength)},
	}
	for what, tt := range tests {
		t.Run(what, func(t *testing.T) {
			got, err := names.Clean(tt.in)
			if err != nil || got != tt.want {
				t.Errorf("Clean(%q) = %q, %v; want %q, nil", tt.in, got, err, tt.want)
			}
		})
	}
}

// Trim removes from the ends what Clean removes, and nothing else: it checks
// neither the length nor the encoding, so other identifiers, such as staff
// IDs, can be trimmed the same way under rules of their own.
func TestTrimRemovesWhatCleanTrims(t *testing.T) {
	tests := map[string]struct{ in, want string }{
		"ASCII whitespace":      {" \t\nN001\r\v\f", "N001"},
		"every invisible space": {string(invisibleSpaces) + "RN" + string(invisibleSpaces), "RN"},
		"inner spaces are kept": {"\u00a0N\u200b001 ", "N\u200b001"},
		"blank":                 {string(invisibleSpaces) + " \t", ""},
		"longer than names may be": {" " + strings.Repeat("a", names.MaxLength+1) + " ",
			strings.Repeat("a", names.MaxLength+1)},
		"not UTF-8 inside": {" a\xffb ", "a\xffb"},
	}
	for what, tt := range tests {
		t.Run(what, func(t *testing.T) {
			if got := names.Trim(tt.in); got != tt.want {
				t.Errorf("Trim(%+q) = %+q, want %+q", tt.in, got, tt.want)
			}
			if cleaned, err := names.Clean(tt.in); err == nil && cleaned != names.Trim(tt.in) {
				t.Errorf("Clean(%+q) = %+q, but Trim gives %+q", tt.in, cleaned, names.Trim(tt.in))
			}
		})
	}
}

func TestCleanRefusesANameWithNoVisibleCharacter(t *testing.T) {
	blank := []string{"", "  ", " \t\n\v\f\r", string(invisibleSpaces), strings.Repeat(" ", names.MaxLength+1)}
	for _, r := range invisibleSpaces {
		blank = append(blank, string(r), " "+string(r)+"\t")
	}
	for _, name := range blank {
		got, err := names.Clean(name)
		if !errors.Is(err, names.ErrEmpty) || errors.Is(err, names.ErrInvalid) || got != "" {
			t.Errorf("Clean(%+q) = %q, %v; want ErrEmpty only", name, got, err)
		}
	}
}

// A name PostgreSQL cannot store as text, or longer than the migrations
// allow, is invalid. The error never quotes the name, which may be long or
// unprintable.
func TestCleanRefusesANameThatCannotBeStored(t *testing.T) {
	invalid := map[string]string{
		"a NUL byte inside":                    "Siam\x00Hospital",
		"a NUL byte alone":                     "\x00",
		"a NUL byte between spaces":            " \x00 ",
		"a byte that is not UTF-8":             "Siam\xffHospital",
		"a cut-off UTF-8 sequence":             "Siam\xe0\xb8",
		"an encoded surrogate half":            "Siam\xed\xa0\x80",
		"invalid UTF-8 between spaces":         " \xff ",
		"one ASCII letter over the maximum":    strings.Repeat("a", names.MaxLength+1),
		"one Thai letter over the maximum":     strings.Repeat("ก", names.MaxLength+1),
		"over the maximum once trimmed, inner": "\u00a0" + strings.Repeat("ก", names.MaxLength) + " ก\u00a0",
	}
	for what, name := range invalid {
		t.Run(what, func(t *testing.T) {
			got, err := names.Clean(name)
			if !errors.Is(err, names.ErrInvalid) || errors.Is(err, names.ErrEmpty) || got != "" {
				t.Errorf("Clean = %q, %v; want ErrInvalid only", got, err)
			}
			quoted := strconv.Quote(name)
			if err != nil && (strings.Contains(err.Error(), name) || strings.Contains(err.Error(), quoted[1:len(quoted)-1])) {
				t.Errorf("error %q quotes the name", err)
			}
		})
	}
}
