// Package people stores staff and their unit memberships. Each person has
// one track and one rank of that track (AC-03), exactly one home unit, and
// any number of secondary units (AC-05).
package people

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
)

// Person is a member of staff.
type Person struct {
	ID      string
	StaffID string
	Name    string
	TrackID string
	RankID  string
	// RankLevel is the level of the person's rank in their track. The lowest
	// rank of every track is at eligibility.LowestRankLevel.
	RankLevel int
	Active    bool
	// Erased reports that the person's data was erased (AC-61): their name
	// and staff ID are anonymous, and they stay inactive.
	Erased bool
	// HomeUnitID is the person's one home unit.
	HomeUnitID string
	// SecondaryUnitIDs are the person's other units, ordered by ID, or nil if
	// they have none.
	SecondaryUnitIDs []string
}

// UnitIDs returns, in a new slice, the person's home unit followed by their
// secondary units, as eligibility.Person wants them. A Person without a home
// unit, such as the zero Person, returns only its secondary units.
func (p Person) UnitIDs() []string {
	ids := make([]string, 0, 1+len(p.SecondaryUnitIDs))
	if p.HomeUnitID != "" {
		ids = append(ids, p.HomeUnitID)
	}
	return append(ids, p.SecondaryUnitIDs...)
}

// NewPerson is the input to Create.
type NewPerson struct {
	StaffID    string
	Name       string
	TrackID    string
	RankID     string
	HomeUnitID string
}

// MaxStaffIDLength is the most characters (Unicode code points) a staff ID
// may have once trimmed. Migration 0004 caps persons.staff_id at the same
// number, in persons_staff_id_length.
const MaxStaffIDLength = 64

// Errors returned by the store, besides db.ErrNotFound.
var (
	// ErrMissingField reports a staff ID or a name with no visible character.
	// For a name, the error also wraps ErrEmptyName.
	ErrMissingField = errors.New("required field is empty")
	// ErrEmptyName reports a name with no visible character. It is
	// names.ErrEmpty, which every store returns for such a name.
	ErrEmptyName = names.ErrEmpty
	// ErrInvalidName reports a name that cannot be stored: one with a NUL
	// byte, one that is not valid UTF-8, or one longer than names.MaxLength
	// characters once trimmed. It is names.ErrInvalid.
	ErrInvalidName = names.ErrInvalid
	// ErrInvalidStaffID reports a staff ID that CleanStaffID refuses as
	// other than empty.
	ErrInvalidStaffID = errors.New("invalid staff ID")
	// ErrDuplicateStaffID reports a staff ID another person of the
	// organisation has.
	ErrDuplicateStaffID = errors.New("another person of the organisation has this staff ID")
	// ErrRankNotInTrack reports a rank of the organisation that is not one of
	// the track's ranks.
	ErrRankNotInTrack = errors.New("the rank does not belong to the track")
	// ErrAlreadyMember reports a unit the person is already a member of, as
	// their home unit or a secondary one.
	ErrAlreadyMember = errors.New("the person is already a member of this unit")
	// ErrErased reports a person whose data was erased (AC-61), who stays
	// inactive.
	ErrErased = errors.New("the person's data was erased")
)

// errEmptyName is the error for a name with no visible character: a missing
// field, and the error every store returns for such a name.
var errEmptyName = fmt.Errorf("%w: %w", ErrMissingField, ErrEmptyName)

// CleanStaffID returns staffID trimmed as names.Clean trims a name (see
// names.Trim), or an error: one wrapping ErrMissingField if nothing is left,
// and one wrapping ErrInvalidStaffID if staffID is not valid UTF-8, has a NUL
// byte, is longer than MaxStaffIDLength characters once trimmed, or is not
// one word of visible characters (see names.Visible): each must be a letter,
// mark, number, punctuation or symbol, not a space, control or format
// character, an unassigned code point, nor a graphic character that shows
// nothing, such as a Hangul filler. No error quotes the staff ID.
//
// Every staff ID CleanStaffID returns passes the checks of migrations 0004
// and 0005, which refuse fewer: they know only the format characters they
// list, such as U+200C and U+202E, and not which code points are unassigned.
func CleanStaffID(staffID string) (string, error) {
	switch {
	case !utf8.ValidString(staffID):
		return "", fmt.Errorf("staff ID is not valid UTF-8: %w", ErrInvalidStaffID)
	case strings.IndexByte(staffID, 0) >= 0:
		return "", fmt.Errorf("staff ID contains a NUL character: %w", ErrInvalidStaffID)
	}
	staffID = names.Trim(staffID)
	if staffID == "" {
		return "", ErrMissingField
	}
	if utf8.RuneCountInString(staffID) > MaxStaffIDLength {
		return "", fmt.Errorf("staff ID is longer than %d characters: %w", MaxStaffIDLength, ErrInvalidStaffID)
	}
	n := 0
	for _, r := range staffID {
		n++
		if !names.Visible(r) {
			return "", fmt.Errorf("character %d of the staff ID is a space or invisible: %w", n, ErrInvalidStaffID)
		}
	}
	return staffID, nil
}

// StaffIDKey returns the form in which two staff IDs are compared: staffID
// with the ASCII letters A to Z lowered and every other character as it is,
// so that N001 and n001 are one person (AC-05) and sign in alike (AC-09).
// It matches persons.staff_id_key, lower(staff_id COLLATE "C"), from
// migration 0011, which is unique within an organisation.
//
// Callers pass the staff ID CleanStaffID returns. StaffIDKey works on bytes,
// lowering A to Z and keeping every other byte, so a string that is not
// valid UTF-8 keeps its bytes too and two different ones never share a key.
func StaffIDKey(staffID string) string {
	b := []byte(staffID)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// Create adds a person with their home membership to the organisation tx is
// scoped to, and returns them as Get does (AC-03, AC-05).
//
// The staff ID is cleaned by CleanStaffID and the name as org.CreateOrg
// cleans an organisation's name, and an error wraps ErrMissingField,
// ErrInvalidStaffID or ErrInvalidName if one cannot be used; for an empty
// name it also wraps ErrEmptyName. A track, rank or home unit that is not the
// organisation's, whether another organisation's, one that exists nowhere or
// an ID that is not a UUID, returns an error wrapping db.ErrNotFound, as does
// a transaction that no organisation scopes, or one scoped to an organisation
// that does not exist; a rank of the organisation that is not one of the
// track's returns one wrapping ErrRankNotInTrack, and a staff ID another
// person of the organisation has, one wrapping ErrDuplicateStaffID. Staff IDs
// are unique only within one organisation. Malformed IDs and the field
// errors are found before the database is reached. No error quotes a staff
// ID or a name.
//
// The person and their home membership are written in one savepoint of tx
// (see db.InSavepoint), so every refusal leaves tx usable: nothing of the
// person is stored, and what tx did before is kept.
func Create(ctx context.Context, tx pgx.Tx, in NewPerson) (Person, error) {
	staffID, err := CleanStaffID(in.StaffID)
	if err != nil {
		return Person{}, fmt.Errorf("create person: staff ID: %w", err)
	}
	name, err := names.Clean(in.Name)
	if errors.Is(err, names.ErrEmpty) {
		err = errEmptyName
	}
	if err != nil {
		return Person{}, fmt.Errorf("create person: name: %w", err)
	}
	for _, ref := range []struct{ what, id string }{
		{"track", in.TrackID}, {"rank", in.RankID}, {"home unit", in.HomeUnitID},
	} {
		if err := db.CheckID(ref.id); err != nil {
			return Person{}, fmt.Errorf("create person: %s: %w", ref.what, err)
		}
	}

	var p Person
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		if err := checkReferences(ctx, sp, in); err != nil {
			return err
		}
		// One statement writes both rows, so the person has their home unit
		// when the statement ends, which persons_home_required checks then
		// under SET CONSTRAINTS ALL IMMEDIATE. The organisation is selected,
		// as in checkReferences, so one deleted since writes nothing.
		var id string
		err := sp.QueryRow(ctx, `
			WITH person AS (
				INSERT INTO persons (staff_id, name, track_id, rank_id)
				SELECT $1::text, $2::text, $3::uuid, $4::uuid FROM orgs WHERE id = current_org_id()
				RETURNING id
			)
			INSERT INTO memberships (person_id, unit_id, is_home)
			SELECT id, $5::uuid, true FROM person
			RETURNING person_id::text`,
			staffID, name, in.TrackID, in.RankID, in.HomeUnitID,
		).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("organisation: %w", db.ErrNotFound)
		}
		if err != nil {
			return writeError(err)
		}
		p, err = get(ctx, sp, id)
		return err
	})
	if err != nil {
		return Person{}, fmt.Errorf("create person: %w", err)
	}
	return p, nil
}

// checkReferences returns nil if in's track, rank and home unit are the
// organisation's, as row-level security shows them to tx, and the rank is one
// of the track's. Otherwise it returns the error Create documents for the
// first that is not, checked in that order, so the error does not depend on
// the order in which PostgreSQL checks the foreign keys.
func checkReferences(ctx context.Context, tx pgx.Tx, in NewPerson) error {
	var trackFound, unitFound bool
	var rankInTrack *bool // nil: no such rank
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM tracks WHERE id = $1::uuid),
		       (SELECT track_id = $1::uuid FROM ranks WHERE id = $2::uuid),
		       EXISTS (SELECT 1 FROM units WHERE id = $3::uuid)
		FROM orgs WHERE id = current_org_id()`,
		in.TrackID, in.RankID, in.HomeUnitID,
	).Scan(&trackFound, &rankInTrack, &unitFound)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	case err != nil:
		return fmt.Errorf("check references: %w", err)
	case !trackFound:
		return fmt.Errorf("track %q: %w", in.TrackID, db.ErrNotFound)
	case rankInTrack == nil:
		return fmt.Errorf("rank %q: %w", in.RankID, db.ErrNotFound)
	case !*rankInTrack:
		return fmt.Errorf("rank %q: %w", in.RankID, ErrRankNotInTrack)
	case !unitFound:
		return fmt.Errorf("home unit %q: %w", in.HomeUnitID, db.ErrNotFound)
	}
	return nil
}

// AddSecondary gives person personID a secondary membership in unit unitID,
// both of the organisation tx is scoped to (AC-05). A person or unit that is
// not the organisation's, whether another organisation's, one that exists
// nowhere or an ID that is not a UUID, returns an error wrapping
// db.ErrNotFound, as does a transaction that no organisation scopes; a unit
// the person is already a member of, as their home unit or a secondary one,
// returns one wrapping ErrAlreadyMember. Malformed IDs are found before the
// database is reached.
//
// The membership is written in a savepoint of tx (see db.InSavepoint), so
// every refusal leaves tx usable: no membership is added, and what tx did
// before is kept.
func AddSecondary(ctx context.Context, tx pgx.Tx, personID, unitID string) error {
	if err := db.CheckID(personID); err != nil {
		return fmt.Errorf("add secondary unit: person: %w", err)
	}
	if err := db.CheckID(unitID); err != nil {
		return fmt.Errorf("add secondary unit: unit: %w", err)
	}
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		// Row-level security shows only the organisation's people and units,
		// and none without one.
		var personFound, unitFound bool
		if err := sp.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM persons WHERE id = $1::uuid), EXISTS (SELECT 1 FROM units WHERE id = $2::uuid)",
			personID, unitID,
		).Scan(&personFound, &unitFound); err != nil {
			return fmt.Errorf("check references: %w", err)
		}
		switch {
		case !personFound:
			return fmt.Errorf("person %q: %w", personID, db.ErrNotFound)
		case !unitFound:
			return fmt.Errorf("unit %q: %w", unitID, db.ErrNotFound)
		}
		if _, err := sp.Exec(ctx,
			"INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1::uuid, $2::uuid, false)",
			personID, unitID,
		); err != nil {
			return writeError(err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("add secondary unit: %w", err)
	}
	return nil
}

// Get returns person id of the organisation tx is scoped to, with their rank
// level and their memberships: the home unit, then the secondary units by ID.
// A person of another organisation, an unknown ID and an ID that is not a
// UUID all return an error wrapping db.ErrNotFound, as does a transaction
// that no organisation scopes.
func Get(ctx context.Context, tx pgx.Tx, id string) (Person, error) {
	if err := db.CheckID(id); err != nil {
		return Person{}, fmt.Errorf("person: %w", err)
	}
	return get(ctx, tx, id)
}

// get reads person id, whose ID is a UUID, in one statement, so the person
// and their memberships come from one snapshot.
func get(ctx context.Context, tx pgx.Tx, id string) (Person, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id::text, p.staff_id, p.name, p.track_id::text, p.rank_id::text, r.level, p.active,
		       p.erased_at IS NOT NULL, m.unit_id::text, m.is_home
		FROM persons p
		JOIN ranks r ON r.org_id = p.org_id AND r.track_id = p.track_id AND r.id = p.rank_id
		LEFT JOIN memberships m ON m.org_id = p.org_id AND m.person_id = p.id
		WHERE p.id = $1::uuid
		ORDER BY m.is_home DESC, m.unit_id`, id)
	if err != nil {
		return Person{}, fmt.Errorf("get person %q: %w", id, err)
	}
	defer rows.Close()

	var p Person
	found := false
	for rows.Next() {
		var unitID *string
		var home *bool
		if err := rows.Scan(&p.ID, &p.StaffID, &p.Name, &p.TrackID, &p.RankID, &p.RankLevel, &p.Active, &p.Erased, &unitID, &home); err != nil {
			return Person{}, fmt.Errorf("get person %q: %w", id, err)
		}
		found = true
		switch {
		case unitID == nil: // no membership
		case *home:
			p.HomeUnitID = *unitID
		default:
			p.SecondaryUnitIDs = append(p.SecondaryUnitIDs, *unitID)
		}
	}
	if err := rows.Err(); err != nil {
		return Person{}, fmt.Errorf("get person %q: %w", id, err)
	}
	if !found {
		return Person{}, fmt.Errorf("person %q: %w", id, db.ErrNotFound)
	}
	return p, nil
}

// writeError returns the package's error for a write to persons or
// memberships that one of their constraints refused, and err itself for any
// other failure. It does not pass the database's error on, because its detail
// repeats the row's values, such as a staff ID. Most of these constraints
// back a check made first, in Go or by checkReferences; they refuse a write
// only if a concurrent transaction got in between, as for a staff ID, or if
// the check and the schema came to disagree.
func writeError(err error) error {
	switch {
	case db.ConstraintViolated(err, "persons_staff_id_unique"), db.ConstraintViolated(err, "persons_staff_id_key_unique"):
		return ErrDuplicateStaffID
	case db.ConstraintViolated(err, "persons_rank_in_track"):
		return ErrRankNotInTrack
	case db.ConstraintViolated(err, "persons_track_fk"):
		return fmt.Errorf("track: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "memberships_person_fk"):
		return fmt.Errorf("person: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "memberships_unit_fk"):
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "memberships_pkey"):
		return ErrAlreadyMember
	case db.ConstraintViolated(err, "persons_org_id_fkey"), db.ConstraintViolated(err, "memberships_org_id_fkey"):
		// The organisation was deleted between the read and the write.
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "persons_name_check"):
		return errEmptyName
	case db.ConstraintViolated(err, "persons_name_length"):
		return ErrInvalidName
	case db.ConstraintViolated(err, "persons_staff_id_check"):
		return ErrMissingField
	case db.ConstraintViolated(err, "persons_staff_id_length"), db.ConstraintViolated(err, "persons_staff_id_one_word"):
		return ErrInvalidStaffID
	}
	return err
}
