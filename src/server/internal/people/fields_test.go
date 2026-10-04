package people_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// Every store refuses a bad name with the same errors, so a caller can branch
// on them whatever it stores.
func TestCreateUsesTheSharedNameErrors(t *testing.T) {
	if people.ErrEmptyName != names.ErrEmpty || people.ErrEmptyName != org.ErrEmptyName || people.ErrEmptyName != track.ErrEmptyName {
		t.Errorf("people.ErrEmptyName = %v, want names.ErrEmpty, which org's and track's are", people.ErrEmptyName)
	}
	if people.ErrInvalidName != names.ErrInvalid || people.ErrInvalidName != org.ErrInvalidName || people.ErrInvalidName != track.ErrInvalidName {
		t.Errorf("people.ErrInvalidName = %v, want names.ErrInvalid, which org's and track's are", people.ErrInvalidName)
	}
}

// A staff ID is trimmed as a name is, and is then one word of visible
// characters, of any script, of at most MaxStaffIDLength characters.
func TestCleanStaffIDKeepsOneWordOfVisibleCharacters(t *testing.T) {
	accepted := map[string]struct{ in, want string }{
		"trimmed":                     {" \tN001\u00a0\u200b", "N001"},
		"punctuation and symbols":     {"EMP-0042/A#1", "EMP-0042/A#1"},
		"Thai, with its marks":        {"พยบ.๐๐๑", "พยบ.๐๐๑"},
		"a symbol outside the BMP":    {"N\U0001F600", "N\U0001F600"},
		"of the maximum length":       {strings.Repeat("ก", people.MaxStaffIDLength), strings.Repeat("ก", people.MaxStaffIDLength)},
		"the maximum once trimmed":    {" " + strings.Repeat("9", people.MaxStaffIDLength) + "\u3000", strings.Repeat("9", people.MaxStaffIDLength)},
		"four-byte characters, whole": {strings.Repeat("\U0001F600", people.MaxStaffIDLength), strings.Repeat("\U0001F600", people.MaxStaffIDLength)},
	}
	for what, c := range accepted {
		t.Run(what, func(t *testing.T) {
			if got, err := people.CleanStaffID(c.in); err != nil || got != c.want {
				t.Errorf("CleanStaffID(%+q) = %+q, %v; want %+q", c.in, got, err, c.want)
			}
		})
	}
}

// invalidStaffIDs are staff IDs CleanStaffID refuses with ErrInvalidStaffID.
var invalidStaffIDs = map[string]string{
	"a space inside":                  "N 001",
	"a tab inside":                    "N\t001",
	"a no-break space inside":         "N\u00a0001",
	"a zero-width space inside":       "N\u200b001",
	"a zero-width non-joiner inside":  "N\u200c001",
	"a right-to-left override inside": "N\u202e001",
	"a soft hyphen inside":            "N\u00ad001",
	// Graphic characters that show nothing (see names.Visible), which the
	// rule before migration 0005 let through.
	"a combining grapheme joiner inside": "N\u034f001",
	"a Hangul choseong filler inside":    "N\u115f001",
	"a Hangul jungseong filler inside":   "N\u1160001",
	"a blank braille pattern inside":     "N\u2800001",
	"a Hangul filler inside":             "N\u3164001",
	"a halfwidth Hangul filler inside":   "N\uffa0001",
	"a control character inside":         "N\x01001",
	"a C1 control character inside":      "N\u0085001",
	"a private-use character":            "N\ue000",
	"an unassigned code point":           "N\u0378",
	"a NUL byte":                         "N\x00001",
	"a byte that is not UTF-8":           "N\xff001",
	"a cut-off UTF-8 sequence":           "N001\xe0\xb8",
	"one character over the cap":         strings.Repeat("ก", people.MaxStaffIDLength+1),
	"four-byte characters, over":         strings.Repeat("\U0001F600", people.MaxStaffIDLength+1),
	"over the cap once trimmed":          " " + strings.Repeat("9", people.MaxStaffIDLength) + "9 ",
	"a NUL byte between spaces":          " \x00 ",
	"a byte that is not UTF-8 in space":  " \xff ",
}

// emptyStaffIDs are staff IDs with no visible character.
var emptyStaffIDs = []string{"", " ", "\t\n", "\u200b\u00a0\u3000\ufeff"}

func TestCleanStaffIDRefusesAStaffIDThatIsNotOneVisibleWord(t *testing.T) {
	for what, id := range invalidStaffIDs {
		t.Run(what, func(t *testing.T) {
			got, err := people.CleanStaffID(id)
			if !errors.Is(err, people.ErrInvalidStaffID) || errors.Is(err, people.ErrMissingField) || got != "" {
				t.Errorf("CleanStaffID(%+.40q) = %q, %v; want ErrInvalidStaffID only", id, got, err)
			}
			notQuoted(t, err, id)
		})
	}
	for _, id := range emptyStaffIDs {
		got, err := people.CleanStaffID(id)
		if !errors.Is(err, people.ErrMissingField) || errors.Is(err, people.ErrInvalidStaffID) || got != "" {
			t.Errorf("CleanStaffID(%+q) = %q, %v; want ErrMissingField only", id, got, err)
		}
	}
}

// Create refuses a bad staff ID, a bad name and an ID that is not a UUID
// before it reaches the database, and the error does not quote what it
// refused. The database refuses several of them with the same errors, so each
// Create runs on a transaction that fails the test if Create reaches it.
func TestCreateRefusesBadFieldsBeforeTheDatabase(t *testing.T) {
	ctx := context.Background()
	const id = "0f8fad5b-d9cb-469f-a165-70867728950e"
	valid := people.NewPerson{StaffID: "N001", Name: "Nurse Ann", TrackID: id, RankID: id, HomeUnitID: id}
	type refusal struct {
		in        people.NewPerson
		want, not []error
		value     string // what the error must not quote
	}
	cases := map[string]refusal{}
	with := func(change func(in *people.NewPerson)) people.NewPerson {
		in := valid
		change(&in)
		return in
	}
	for what, staffID := range invalidStaffIDs {
		cases["staff ID with "+what] = refusal{with(func(in *people.NewPerson) { in.StaffID = staffID }),
			[]error{people.ErrInvalidStaffID}, []error{people.ErrMissingField, people.ErrInvalidName}, staffID}
	}
	for i, staffID := range emptyStaffIDs {
		cases["empty staff ID "+strconv.Itoa(i)] = refusal{with(func(in *people.NewPerson) { in.StaffID = staffID }),
			[]error{people.ErrMissingField}, []error{people.ErrInvalidStaffID, people.ErrEmptyName}, ""}
	}
	for what, name := range map[string]string{
		"empty":                          "",
		"blank":                          " \t",
		"of invisible spaces":            "\u200b\u00a0\u3000",
		"of byte order marks":            "\ufeff\u2060",
		"a no-break space and a newline": "\u00a0\n",
	} {
		cases["AC-05/name "+what] = refusal{with(func(in *people.NewPerson) { in.Name = name }),
			[]error{people.ErrMissingField, people.ErrEmptyName}, []error{people.ErrInvalidName, people.ErrInvalidStaffID}, ""}
	}
	for what, name := range map[string]string{
		"with a NUL byte":            "Nurse\x00Ann",
		"not UTF-8":                  "Nurse\xffAnn",
		"one character over the cap": strings.Repeat("ก", names.MaxLength+1),
		"over the cap once trimmed":  "\u00a0" + strings.Repeat("a", names.MaxLength) + " a\u00a0",
	} {
		cases["name "+what] = refusal{with(func(in *people.NewPerson) { in.Name = name }),
			[]error{people.ErrInvalidName}, []error{people.ErrEmptyName, people.ErrMissingField}, name}
	}
	for what, malformed := range map[string]string{
		"the nil UUID":    "00000000-0000-0000-0000-000000000000",
		"empty":           "",
		"not a UUID":      "not-a-uuid",
		"padded":          " " + id + " ",
		"in braces":       "{" + id + "}",
		"without hyphens": strings.ReplaceAll(id, "-", ""),
		"very long":       strings.Repeat("x", 10_000),
	} {
		cases["AC-03/track ID "+what] = refusal{with(func(in *people.NewPerson) { in.TrackID = malformed }),
			[]error{db.ErrNotFound}, []error{people.ErrRankNotInTrack}, malformed}
		cases["AC-03/rank ID "+what] = refusal{with(func(in *people.NewPerson) { in.RankID = malformed }),
			[]error{db.ErrNotFound}, []error{people.ErrRankNotInTrack}, malformed}
		cases["AC-05/home unit ID "+what] = refusal{with(func(in *people.NewPerson) { in.HomeUnitID = malformed }),
			[]error{db.ErrNotFound}, nil, malformed}
	}

	for what, c := range cases {
		t.Run(what, func(t *testing.T) {
			_, err := people.Create(ctx, testdb.NoDatabaseTx(t), c.in)
			for _, want := range c.want {
				if !errors.Is(err, want) {
					t.Errorf("error = %v, want it to wrap %v", err, want)
				}
			}
			for _, not := range c.not {
				if errors.Is(err, not) {
					t.Errorf("error = %v, want it not to wrap %v", err, not)
				}
			}
			notQuoted(t, err, c.value)
		})
	}
}

// Get and AddSecondary answer an ID that is not a UUID, or is the nil UUID, as
// not found, without reaching the database, whose failure to cast it would
// abort the caller's transaction, and without quoting it.
func TestAC05GetAndAddSecondaryAnswerAMalformedIDAsNotFound(t *testing.T) {
	ctx := context.Background()
	const id = "0f8fad5b-d9cb-469f-a165-70867728950e"
	calls := map[string]func(tx pgx.Tx, malformed string) error{
		"Get": func(tx pgx.Tx, malformed string) error {
			_, err := people.Get(ctx, tx, malformed)
			return err
		},
		"AddSecondary with a malformed person": func(tx pgx.Tx, malformed string) error {
			return people.AddSecondary(ctx, tx, malformed, id)
		},
		"AddSecondary with a malformed unit": func(tx pgx.Tx, malformed string) error {
			return people.AddSecondary(ctx, tx, id, malformed)
		},
	}
	for name, call := range calls {
		for _, malformed := range []string{"00000000-0000-0000-0000-000000000000", "", "not-a-uuid", id + "\n", "{" + id + "}", id[:35] + "g", strings.Repeat("x", 10_000), "\xff"} {
			t.Run("AC-05/"+name, func(t *testing.T) {
				err := call(testdb.NoDatabaseTx(t), malformed)
				if !errors.Is(err, db.ErrNotFound) || errors.Is(err, people.ErrAlreadyMember) {
					t.Errorf("%s(%.40q): error = %v, want ErrNotFound only", name, malformed, err)
				}
				notQuoted(t, err, malformed)
			})
		}
	}
}

// notQuoted fails the test if err's text contains value, as it is or quoted.
func notQuoted(t *testing.T, err error, value string) {
	t.Helper()
	if err == nil || strings.TrimSpace(value) == "" {
		return
	}
	quoted := strconv.Quote(value)
	if msg := err.Error(); strings.Contains(msg, value) || strings.Contains(msg, quoted[1:len(quoted)-1]) {
		t.Errorf("error %.80q quotes %.40q", msg, value)
	}
}
