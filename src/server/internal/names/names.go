// Package names cleans and checks the names people give to what Vein stores:
// organisations, units, tracks, ranks and people. Its rules are the name
// checks of the migrations, so a name Clean returns is one the database
// stores, and every store refuses a bad name with the same errors.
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
// ranks from 0003, persons from 0004.
const MaxLength = 200

// Clean returns name trimmed (see Trim), or an error: ErrEmpty if no visible
// character is left (see Visible), and one wrapping ErrInvalid if PostgreSQL
// cannot store name as text, which holds no NUL byte and only valid UTF-8, or
// if it is longer than MaxLength once trimmed. No error quotes the name.
//
// Every name Clean returns passes name_has_visible_char, which every name
// check calls from migration 0005, and Clean refuses more: every format
// character, control and unassigned code point counts as invisible.
func Clean(name string) (string, error) {
	switch {
	case !utf8.ValidString(name):
		return "", fmt.Errorf("name is not valid UTF-8: %w", ErrInvalid)
	case strings.IndexByte(name, 0) >= 0:
		return "", fmt.Errorf("name contains a NUL character: %w", ErrInvalid)
	}
	name = Trim(name)
	if !hasVisible(name) {
		return "", ErrEmpty
	}
	if utf8.RuneCountInString(name) > MaxLength {
		return "", fmt.Errorf("name is longer than %d characters: %w", MaxLength, ErrInvalid)
	}
	return name, nil
}

// Trim removes from both ends of s every character the name checks of
// migrations 0001 to 0004 treated as blank: Unicode white space, which takes
// in ASCII whitespace and the no-break spaces, and the zero-width characters
// U+180E, U+200B, U+2060 and U+FEFF. It is what Clean trims, without Clean's
// checks, for identifiers that have rules of their own, such as a person's
// staff ID. It leaves the other invisible characters, such as U+200C, which
// Clean refuses only when nothing visible is left.
func Trim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		switch r {
		case 0x180E, 0x200B, 0x2060, 0xFEFF:
			return true
		}
		return unicode.IsSpace(r)
	})
}

// invisible are the characters Unicode counts as graphic that show nothing on
// their own: the combining grapheme joiner, the Hangul fillers and the blank
// braille pattern.
var invisible = map[rune]bool{0x034F: true, 0x115F: true, 0x1160: true, 0x2800: true, 0x3164: true, 0xFFA0: true}

// Visible reports whether r shows on its own: a letter, mark, number,
// punctuation or symbol that is not a space and not one of the graphic
// characters that show nothing. Format characters, such as U+200C or U+202E,
// controls and unassigned code points are not visible.
func Visible(r rune) bool {
	return unicode.IsGraphic(r) && !unicode.IsSpace(r) && !invisible[r]
}

// hasVisible reports whether s has a visible character.
func hasVisible(s string) bool {
	for _, r := range s {
		if Visible(r) {
			return true
		}
	}
	return false
}
