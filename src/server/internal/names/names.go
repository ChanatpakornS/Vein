// Package names cleans and checks the names people give to what Vein stores:
// organisations, units, tracks and ranks. Its rules are the name checks of the
// migrations, so a name Clean returns is one the database stores, and every
// store refuses a bad name with the same errors.
package names

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrEmpty reports a name with no visible character.
var ErrEmpty = errors.New("name is required")

// ErrInvalid reports a name that cannot be stored: one with a NUL byte, one
// that is not valid UTF-8, or one longer than MaxLength characters.
var ErrInvalid = errors.New("invalid name")

// MaxLength is the most characters (Unicode code points) a name may have once
// trimmed. Each name column caps its length at the same number in a
// <table>_name_length check: orgs and units from migration 0002, tracks and
// ranks from 0003.
const MaxLength = 200

// Clean returns name trimmed (see trim), or an error: ErrEmpty if nothing is
// left, and one wrapping ErrInvalid if PostgreSQL cannot store name as text,
// which holds no NUL byte and only valid UTF-8, or if it is longer than
// MaxLength once trimmed. No error quotes the name.
func Clean(name string) (string, error) {
	switch {
	case !utf8.ValidString(name):
		return "", fmt.Errorf("name is not valid UTF-8: %w", ErrInvalid)
	case strings.IndexByte(name, 0) >= 0:
		return "", fmt.Errorf("name contains a NUL character: %w", ErrInvalid)
	}
	name = trim(name)
	if name == "" {
		return "", ErrEmpty
	}
	if utf8.RuneCountInString(name) > MaxLength {
		return "", fmt.Errorf("name is longer than %d characters: %w", MaxLength, ErrInvalid)
	}
	return name, nil
}

// trim removes from both ends of name every character the name checks in the
// migrations treat as blank: Unicode white space, which takes in ASCII
// whitespace and the no-break spaces, and the zero-width characters U+180E,
// U+200B, U+2060 and U+FEFF.
func trim(name string) string {
	return strings.TrimFunc(name, func(r rune) bool {
		switch r {
		case 0x180E, 0x200B, 0x2060, 0xFEFF:
			return true
		}
		return unicode.IsSpace(r)
	})
}
