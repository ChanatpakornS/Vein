// Package shifttype stores the shift types an organisation's rosters use
// (AC-04): what a code such as ช means, when it starts and for how long, in
// which colour it shows, which track works it, and optionally the unit it
// belongs to.
package shifttype

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// MinutesPerDay is the length of a day, and the longest a shift type lasts.
const MinutesPerDay = 24 * 60

// MaxCodeLength is the most characters a code may have, as
// shift_types_code_length caps it.
const MaxCodeLength = 16

// Type is a shift type.
type Type struct {
	ID    string
	Code  string
	Label string
	// Start is the local time the shift starts, in minutes after midnight in
	// the organisation's time zone.
	Start int
	// Length is how long the shift lasts, in minutes; Start plus Length may
	// pass midnight.
	Length int
	// Colour is #rrggbb, in lower case.
	Colour  string
	TrackID string
	// UnitID is the unit the type belongs to, or empty for one that applies
	// across the organisation.
	UnitID string
}

// CrossesMidnight reports whether the shift ends on the day after it starts.
func (t Type) CrossesMidnight() bool { return t.Start+t.Length > MinutesPerDay }

// Fields are what Create and Update set.
type Fields struct {
	Code, Label   string
	Start, Length int
	Colour        string
	TrackID       string
	UnitID        string // empty: across the organisation
}

// Errors returned by the store, besides db.ErrNotFound and the name errors
// for a label.
var (
	ErrInvalidCode   = errors.New("a code is one word of 1 to 16 visible characters")
	ErrInvalidStart  = errors.New("a start time is HH:MM, from 00:00 to 23:59")
	ErrInvalidLength = errors.New("a shift lasts from 1 minute to 24 hours")
	ErrInvalidColour = errors.New("a colour is #rrggbb")
	ErrDuplicateCode = errors.New("another shift type of the track and unit has this code")
	// ErrTypeInUse reports moving a shift type that shifts use to another
	// track: a shift's track is its type's (AC-15).
	ErrTypeInUse = errors.New("a shift type that shifts use keeps its track")
)

var (
	colourFormat = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	clockFormat  = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

// ParseClock returns the minutes after midnight of a time written HH:MM, or
// ErrInvalidStart.
func ParseClock(s string) (int, error) {
	if !clockFormat.MatchString(s) {
		return 0, ErrInvalidStart
	}
	return int(s[0]-'0')*600 + int(s[1]-'0')*60 + int(s[3]-'0')*10 + int(s[4]-'0'), nil
}

// Clock returns minutes after midnight written HH:MM.
func Clock(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }

// CleanCode returns code trimmed as a name is, or ErrInvalidCode if nothing
// is left, it is longer than MaxCodeLength characters, or a character of it
// is not visible (see names.Visible).
func CleanCode(code string) (string, error) {
	if !utf8.ValidString(code) {
		return "", ErrInvalidCode
	}
	code = names.Trim(code)
	if code == "" || utf8.RuneCountInString(code) > MaxCodeLength {
		return "", ErrInvalidCode
	}
	for _, r := range code {
		if !names.Visible(r) {
			return "", ErrInvalidCode
		}
	}
	return code, nil
}

// clean checks and cleans f, before the database is reached.
func clean(f Fields) (Fields, error) {
	var err error
	if f.Code, err = CleanCode(f.Code); err != nil {
		return Fields{}, err
	}
	if f.Label, err = names.Clean(f.Label); err != nil {
		return Fields{}, err
	}
	if f.Start < 0 || f.Start >= MinutesPerDay {
		return Fields{}, ErrInvalidStart
	}
	if f.Length < 1 || f.Length > MinutesPerDay {
		return Fields{}, ErrInvalidLength
	}
	f.Colour = strings.ToLower(f.Colour)
	if !colourFormat.MatchString(f.Colour) {
		return Fields{}, ErrInvalidColour
	}
	if err := db.CheckID(f.TrackID); err != nil {
		return Fields{}, fmt.Errorf("track: %w", err)
	}
	if f.UnitID != "" {
		if err := db.CheckID(f.UnitID); err != nil {
			return Fields{}, fmt.Errorf("unit: %w", err)
		}
	}
	return f, nil
}

const columns = "id::text, code, label, start_minute, length_minutes, colour, track_id::text, coalesce(unit_id::text, '')"

func scan(row pgx.Row) (Type, error) {
	var t Type
	err := row.Scan(&t.ID, &t.Code, &t.Label, &t.Start, &t.Length, &t.Colour, &t.TrackID, &t.UnitID)
	return t, err
}

// Create adds a shift type to the organisation tx is scoped to (AC-04). A
// track or unit that is not the organisation's returns an error wrapping
// db.ErrNotFound; a code the track already has at the same unit, or across
// the organisation when f has no unit, one wrapping ErrDuplicateCode. It
// writes in a savepoint, so a refusal leaves tx usable.
func Create(ctx context.Context, tx pgx.Tx, f Fields) (Type, error) {
	f, err := clean(f)
	if err != nil {
		return Type{}, fmt.Errorf("create shift type: %w", err)
	}
	var t Type
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		t, err = scan(sp.QueryRow(ctx, `
			INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id, unit_id)
			VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')::uuid) RETURNING `+columns,
			f.Code, f.Label, f.Start, f.Length, f.Colour, f.TrackID, f.UnitID))
		return writeError(err)
	})
	if err != nil {
		return Type{}, fmt.Errorf("create shift type: %w", err)
	}
	return t, nil
}

// Update sets every field of shift type id to f, with Create's checks and
// refusals; a type that is not the organisation's returns an error wrapping
// db.ErrNotFound, and a new track for a type that shifts use one wrapping
// ErrTypeInUse. Shifts keep the times they were written with.
func Update(ctx context.Context, tx pgx.Tx, id string, f Fields) (Type, error) {
	if err := db.CheckID(id); err != nil {
		return Type{}, fmt.Errorf("update shift type: %w", err)
	}
	f, err := clean(f)
	if err != nil {
		return Type{}, fmt.Errorf("update shift type: %w", err)
	}
	var t Type
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		t, err = scan(sp.QueryRow(ctx, `
			UPDATE shift_types SET code = $2, label = $3, start_minute = $4, length_minutes = $5, colour = $6,
			       track_id = $7, unit_id = NULLIF($8, '')::uuid
			WHERE id = $1 RETURNING `+columns,
			id, f.Code, f.Label, f.Start, f.Length, f.Colour, f.TrackID, f.UnitID))
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("shift type %q: %w", id, db.ErrNotFound)
		}
		return writeError(err)
	})
	if err != nil {
		return Type{}, fmt.Errorf("update shift type: %w", err)
	}
	return t, nil
}

// Get returns shift type id of the organisation tx is scoped to, or an
// error wrapping db.ErrNotFound.
func Get(ctx context.Context, tx pgx.Tx, id string) (Type, error) {
	if err := db.CheckID(id); err != nil {
		return Type{}, fmt.Errorf("shift type: %w", err)
	}
	t, err := scan(tx.QueryRow(ctx, "SELECT "+columns+" FROM shift_types WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Type{}, fmt.Errorf("shift type %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Type{}, fmt.Errorf("get shift type: %w", err)
	}
	return t, nil
}

// List returns the organisation's shift types by code, then start, then ID.
func List(ctx context.Context, tx pgx.Tx) ([]Type, error) {
	rows, err := tx.Query(ctx, "SELECT "+columns+" FROM shift_types ORDER BY code, start_minute, id")
	if err != nil {
		return nil, fmt.Errorf("list shift types: %w", err)
	}
	types, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Type, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("list shift types: %w", err)
	}
	return types, nil
}

// Match returns the type a roster of unit unitID means by code for a person
// of track trackID (AC-04): of the track's types with that code, the one of
// the nearest unit at or above unitID, or else the organisation-wide one. A
// type of a unit that is not unitID or one of its ancestors does not match.
// It cleans code as Create does and takes the IDs in any case. A code
// CleanCode refuses returns an error wrapping ErrInvalidCode, and a unit
// tree does not have one wrapping org.ErrUnknownUnit; found is false with
// a nil error only when no type matches.
func Match(tree *org.Tree, types []Type, code, trackID, unitID string) (match Type, found bool, err error) {
	code, err = CleanCode(code)
	if err != nil {
		return Type{}, false, fmt.Errorf("match shift type: %w", err)
	}
	trackID, unitID = strings.ToLower(trackID), strings.ToLower(unitID)
	if _, err := tree.Depth(unitID); err != nil {
		return Type{}, false, fmt.Errorf("match shift type: %w", err)
	}
	bestDepth := -1
	for _, t := range types {
		if t.Code != code || t.TrackID != trackID {
			continue
		}
		depth := 0 // an organisation-wide type ranks with the root
		if t.UnitID != "" {
			inside, err := tree.Contains(t.UnitID, unitID)
			if err != nil || !inside {
				continue
			}
			if depth, err = tree.Depth(t.UnitID); err != nil {
				continue
			}
			depth++ // a type of the root still beats an organisation-wide one
		}
		if depth > bestDepth {
			match, bestDepth, found = t, depth, true
		}
	}
	return match, found, nil
}

// writeError returns the package's error for a write the table's
// constraints refused, nil for nil, and err itself otherwise, which callers
// log and never show.
func writeError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.ConstraintViolated(err, "shift_types_code_unique"):
		return ErrDuplicateCode
	case db.ConstraintViolated(err, "shifts_type_fk"):
		return ErrTypeInUse
	case db.ConstraintViolated(err, "shift_types_code_check"), db.ConstraintViolated(err, "shift_types_code_length"):
		return ErrInvalidCode
	case db.ConstraintViolated(err, "shift_types_start_check"):
		return ErrInvalidStart
	case db.ConstraintViolated(err, "shift_types_length_check"):
		return ErrInvalidLength
	case db.ConstraintViolated(err, "shift_types_colour_format"):
		return ErrInvalidColour
	case db.ConstraintViolated(err, "shift_types_track_fk"):
		return fmt.Errorf("track: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "shift_types_unit_fk"):
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "shift_types_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
