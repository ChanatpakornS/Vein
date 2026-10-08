package names_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"unicode"
	"unicode/utf16"

	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// Every name of one character that names.Clean accepts, from any code point
// but a surrogate, which is no character, name_has_visible_char accepts too.
// A name Clean accepts has a character it accepts alone, which the check
// then keeps as visible too, so the database stores every name Clean
// returns. The converse need not hold: Clean refuses more. One query checks
// every code point Clean accepts.
func TestEveryCharacterCleanAcceptsTheDatabaseAccepts(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	var accepted []int32
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if utf16.IsSurrogate(r) {
			continue
		}
		if _, err := names.Clean(string(r)); err == nil {
			accepted = append(accepted, r)
		}
	}
	// The premise: Clean accepts the letters, marks, numbers, punctuation
	// and symbols of every script, well over 100,000 code points.
	if len(accepted) < 100_000 {
		t.Fatalf("premise: names.Clean accepts %d single code points, want well over 100,000", len(accepted))
	}
	var refused []int32
	if err := app.QueryRow(ctx, `
		SELECT coalesce(array_agg(c ORDER BY c), '{}')
		FROM unnest($1::int4[]) AS c
		WHERE NOT public.name_has_visible_char(chr(c))`, accepted).Scan(&refused); err != nil {
		t.Fatal(err)
	}
	for _, r := range refused {
		t.Errorf("U+%04X: names.Clean accepts it alone, but name_has_visible_char refuses it", r)
	}
}

// The names Clean accepts must be names the database stores, and over the
// General Punctuation block, where most invisible characters live, the two
// must agree exactly: a name of one character from U+2000 to U+206F is
// refused by names.Clean exactly when name_has_visible_char refuses it.
func TestCleanAndTheDatabaseAgreeOnVisibleCharacters(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	for r := rune(0x2000); r <= 0x206F; r++ {
		name := string(r)
		_, err := names.Clean(name)
		goRefuses := errors.Is(err, names.ErrEmpty)
		var dbAccepts bool
		if err := app.QueryRow(ctx, "SELECT public.name_has_visible_char($1)", name).Scan(&dbAccepts); err != nil {
			t.Fatal(err)
		}
		if goRefuses == dbAccepts {
			t.Errorf("U+%04X: names.Clean refuses = %v, name_has_visible_char accepts = %v; want them to agree", r, goRefuses, dbAccepts)
		}
	}
	// Outside the block, the characters VEIN-013 adds.
	for _, r := range []rune{0x00AD, 0x034F, 0x115F, 0x1160, 0x2800, 0x3164, 0xFFA0} {
		t.Run(fmt.Sprintf("U+%04X", r), func(t *testing.T) {
			if _, err := names.Clean(string(r) + string(r)); !errors.Is(err, names.ErrEmpty) {
				t.Errorf("names.Clean = %v, want ErrEmpty", err)
			}
			var dbAccepts bool
			if err := app.QueryRow(ctx, "SELECT public.name_has_visible_char($1)", string(r)+string(r)).Scan(&dbAccepts); err != nil {
				t.Fatal(err)
			}
			if dbAccepts {
				t.Error("name_has_visible_char accepts it, want it refused")
			}
		})
	}
}
