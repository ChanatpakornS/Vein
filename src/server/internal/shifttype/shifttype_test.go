package shifttype_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is Hospital → Ward 5A, with a Nursing track.
type fixture struct {
	pool    *db.AppPool
	org     org.Org
	ward    org.Unit
	nursing track.Track
}

func newFixture(t *testing.T, pool *db.AppPool) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if f.ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"RN"})
		return err
	})
	return f
}

// create commits a shift type and returns it, or the refusal.
func (f fixture) create(t *testing.T, in shifttype.Fields) (shifttype.Type, error) {
	t.Helper()
	var st shifttype.Type
	var refused error
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		st, refused = shifttype.Create(context.Background(), tx, in)
		return nil
	})
	return st, refused
}

func (f fixture) morning() shifttype.Fields {
	return shifttype.Fields{Code: "ช", Label: "Morning", Start: 7 * 60, Length: 8 * 60, Colour: "#FFD700", TrackID: f.nursing.ID}
}

// AC-04: an Org Admin defines a shift type with code, label, start time,
// length, colour, track and an optional unit; a type may cross midnight.
func TestAC04ShiftTypesAreStoredAndListed(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	morning, err := f.create(t, f.morning())
	if err != nil {
		t.Fatal(err)
	}
	if morning.Colour != "#ffd700" || morning.UnitID != "" || morning.CrossesMidnight() {
		t.Errorf("morning = %+v, want the colour in lower case, no unit, within the day", morning)
	}
	night, err := f.create(t, shifttype.Fields{Code: "ด", Label: "Night", Start: 20 * 60, Length: 12 * 60, Colour: "#000080",
		TrackID: f.nursing.ID, UnitID: f.ward.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !night.CrossesMidnight() || night.UnitID != f.ward.ID {
		t.Errorf("night = %+v, want it to cross midnight in Ward 5A", night)
	}
	t.Run("AC-04/the same code at a unit stands beside the organisation's", func(t *testing.T) {
		in := f.morning()
		in.UnitID, in.Start = f.ward.ID, 6*60+30
		if _, err := f.create(t, in); err != nil {
			t.Error(err)
		}
	})
	t.Run("AC-04/a code is unique per track and unit", func(t *testing.T) {
		if _, err := f.create(t, f.morning()); !errors.Is(err, shifttype.ErrDuplicateCode) {
			t.Errorf("a second organisation-wide ช = %v, want ErrDuplicateCode", err)
		}
	})
	t.Run("AC-04/update", func(t *testing.T) {
		in := f.morning()
		in.Label, in.Length = "Morning (long)", 12*60
		testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			got, err := shifttype.Update(context.Background(), tx, morning.ID, in)
			if err == nil && (got.Label != "Morning (long)" || got.Length != 720) {
				t.Errorf("updated = %+v", got)
			}
			return err
		})
	})
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		types, err := shifttype.List(context.Background(), tx)
		if err == nil && len(types) != 3 {
			t.Errorf("List = %+v, want 3 types", types)
		}
		return err
	})
}

// AC-04: a shift type's fields are checked before the database is reached.
func TestAC04ShiftTypeFieldsAreChecked(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	for _, c := range []struct {
		name string
		edit func(*shifttype.Fields)
		want error
	}{
		{"AC-04/an empty code", func(in *shifttype.Fields) { in.Code = " " }, shifttype.ErrInvalidCode},
		{"AC-04/a code of two words", func(in *shifttype.Fields) { in.Code = "a b" }, shifttype.ErrInvalidCode},
		{"AC-04/a code over 16 characters", func(in *shifttype.Fields) { in.Code = "ABCDEFGHIJKLMNOPQ" }, shifttype.ErrInvalidCode},
		{"AC-04/an empty label", func(in *shifttype.Fields) { in.Label = "" }, names.ErrEmpty},
		{"AC-04/a start at 24:00", func(in *shifttype.Fields) { in.Start = 24 * 60 }, shifttype.ErrInvalidStart},
		{"AC-04/no length", func(in *shifttype.Fields) { in.Length = 0 }, shifttype.ErrInvalidLength},
		{"AC-04/longer than a day", func(in *shifttype.Fields) { in.Length = 24*60 + 1 }, shifttype.ErrInvalidLength},
		{"AC-04/a colour by name", func(in *shifttype.Fields) { in.Colour = "gold" }, shifttype.ErrInvalidColour},
		{"AC-04/an unknown track", func(in *shifttype.Fields) { in.TrackID = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01" }, db.ErrNotFound},
		{"AC-04/an unknown unit", func(in *shifttype.Fields) { in.UnitID = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01" }, db.ErrNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := f.morning()
			c.edit(&in)
			if _, err := f.create(t, in); !errors.Is(err, c.want) {
				t.Errorf("Create = %v, want %v", err, c.want)
			}
		})
	}
	for clock, want := range map[string]int{"00:00": 0, "07:30": 450, "23:59": 1439} {
		if got, err := shifttype.ParseClock(clock); err != nil || got != want || shifttype.Clock(got) != clock {
			t.Errorf("ParseClock(%q) = %d, %v; want %d", clock, got, err, want)
		}
	}
	for _, bad := range []string{"24:00", "7:30", "07:60", "0730", ""} {
		if _, err := shifttype.ParseClock(bad); !errors.Is(err, shifttype.ErrInvalidStart) {
			t.Errorf("ParseClock(%q) = %v, want ErrInvalidStart", bad, err)
		}
	}
}

// AC-04: a roster's code maps to the type of the nearest unit at or above
// the roster's unit, for the person's track, else to the organisation's.
func TestAC04MatchPicksTheNearestUnitsType(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery"},
		{ID: "ward-5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "team", ParentID: "ward-5a", Name: "Team"},
		{ID: "ward-3a", ParentID: "hospital", Name: "Ward 3A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	types := []shifttype.Type{
		{ID: "org-wide", Code: "ช", TrackID: "nursing"},
		{ID: "at-root", Code: "บ", TrackID: "nursing", UnitID: "hospital"},
		{ID: "org-wide-b", Code: "บ", TrackID: "nursing"},
		{ID: "surgery", Code: "ช", TrackID: "nursing", UnitID: "surgery"},
		{ID: "ward-5a", Code: "ช", TrackID: "nursing", UnitID: "ward-5a"},
		{ID: "medicine", Code: "ช", TrackID: "medicine"},
	}
	for _, c := range []struct {
		code, track, unit, want string
	}{
		{"ช", "nursing", "ward-5a", "ward-5a"},
		{"ช", "nursing", "team", "ward-5a"},
		{"ช", "nursing", "surgery", "surgery"},
		{"ช", "nursing", "ward-3a", "org-wide"},
		{"ช", "medicine", "ward-5a", "medicine"},
		{"บ", "nursing", "ward-3a", "at-root"},
		{"ด", "nursing", "ward-5a", ""},
		{"ช", "pharmacy", "ward-5a", ""},
	} {
		got, ok, err := shifttype.Match(tree, types, c.code, c.track, c.unit)
		if err != nil || ok != (c.want != "") || got.ID != c.want {
			t.Errorf("Match(%s, %s, %s) = %q, %v, %v; want %q", c.code, c.track, c.unit, got.ID, ok, err, c.want)
		}
	}
}

// AC-04: Match cleans what a roster cell holds as a code is cleaned when it
// is stored, takes IDs in any case, and refuses a unit the tree does not
// have rather than falling back to the organisation's types.
func TestAC04MatchCleansItsInputsAndRefusesAnUnknownUnit(t *testing.T) {
	const hospital, ward = "6f1c0000-0000-4000-8000-000000000001", "6f1c0000-0000-4000-8000-00000000000a"
	const nursing = "6f1c0000-0000-4000-8000-0000000000bb"
	tree, err := org.NewTree([]org.Unit{
		{ID: hospital, Name: "Hospital"},
		{ID: ward, ParentID: hospital, Name: "Ward 5A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	types := []shifttype.Type{
		{ID: "org-wide", Code: "ช", TrackID: nursing},
		{ID: "ward", Code: "ช", TrackID: nursing, UnitID: ward},
	}
	for _, c := range []struct {
		name, code, track, unit string
	}{
		{"AC-04/a trailing space", "ช ", nursing, ward},
		{"AC-04/a zero-width space", "\u200bช\u200b", nursing, ward},
		{"AC-04/upper-case IDs", "ช", strings.ToUpper(nursing), strings.ToUpper(ward)},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok, err := shifttype.Match(tree, types, c.code, c.track, c.unit)
			if err != nil || !ok || got.ID != "ward" {
				t.Errorf("Match(%q, %s, %s) = %q, %v, %v; want the ward's", c.code, c.track, c.unit, got.ID, ok, err)
			}
		})
	}
	t.Run("AC-04/an unknown unit is an error", func(t *testing.T) {
		got, ok, err := shifttype.Match(tree, types, "ช", nursing, "6f1c0000-0000-4000-8000-0000000000ff")
		if !errors.Is(err, org.ErrUnknownUnit) || ok {
			t.Errorf("Match at an unknown unit = %q, %v, %v; want org.ErrUnknownUnit", got.ID, ok, err)
		}
	})
	t.Run("AC-04/a code that is not one is an error", func(t *testing.T) {
		for _, code := range []string{"", "  ", "a b", "\x00"} {
			if _, ok, err := shifttype.Match(tree, types, code, nursing, ward); !errors.Is(err, shifttype.ErrInvalidCode) || ok {
				t.Errorf("Match(%q) = %v, %v; want ErrInvalidCode", code, ok, err)
			}
		}
	})
}

// AC-58: another organisation's track, unit and shift type read as missing.
func TestAC58AnotherOrganisationsShiftTypeIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	theirs, err := other.create(t, other.morning())
	if err != nil {
		t.Fatal(err)
	}
	in := f.morning()
	in.TrackID = other.nursing.ID
	if _, err := f.create(t, in); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("with another organisation's track = %v, want ErrNotFound", err)
	}
	in = f.morning()
	in.UnitID = other.ward.ID
	if _, err := f.create(t, in); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("at another organisation's unit = %v, want ErrNotFound", err)
	}
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := shifttype.Get(context.Background(), tx, theirs.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Get another organisation's type = %v, want ErrNotFound", err)
		}
		if _, err := shifttype.Update(context.Background(), tx, theirs.ID, f.morning()); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Update another organisation's type = %v, want ErrNotFound", err)
		}
		return nil
	})
}
