package people

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// ErrHomeMembership reports removing a person's home membership, which
// every person keeps (AC-05); an import or a new home replaces it.
var ErrHomeMembership = errors.New("a person's home unit cannot be removed")

// List returns every person of the organisation tx is scoped to, by staff
// ID, each as Get returns them. A transaction that no organisation scopes
// sees no one.
func List(ctx context.Context, tx pgx.Tx) ([]Person, error) {
	list, err := listWhere(ctx, tx, "true")
	if err != nil {
		return nil, fmt.Errorf("list people: %w", err)
	}
	return list, nil
}

// Members returns the people with a membership of unit unitID, home or
// secondary, active or not, by staff ID, each as Get returns them. A unit
// that is not the organisation's has none; an ID that is not a UUID returns
// an error wrapping db.ErrNotFound.
func Members(ctx context.Context, tx pgx.Tx, unitID string) ([]Person, error) {
	if err := db.CheckID(unitID); err != nil {
		return nil, fmt.Errorf("list members: unit: %w", err)
	}
	list, err := listWhere(ctx, tx, `EXISTS (SELECT 1 FROM memberships x
		WHERE x.org_id = p.org_id AND x.person_id = p.id AND x.unit_id = $1::uuid)`, unitID)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	return list, nil
}

// ByIDs returns the people of ids that are the organisation's, each once,
// by staff ID, each as Get returns them: a caller that needs a few people
// reads only those (AC-51), not everyone. An ID that is no one's is left
// out, and one that is not a UUID returns an error wrapping db.ErrNotFound.
func ByIDs(ctx context.Context, tx pgx.Tx, ids []string) ([]Person, error) {
	for _, id := range ids {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("list people by id: %w", err)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	list, err := listWhere(ctx, tx, "p.id = ANY($1::uuid[])", ids)
	if err != nil {
		return nil, fmt.Errorf("list people by id: %w", err)
	}
	return list, nil
}

// Key is where a person sorts in the people list: by staff ID, then ID
// (AC-73). A page of the list starts after one.
type Key struct {
	StaffID, ID string
}

// PageQuery asks for a page of the people list (AC-73): the people at home
// in one of HomeUnits whose name or staff ID contains Search, in any case
// ("" for everyone), after After (nil for the first page), Limit of them
// at most.
type PageQuery struct {
	HomeUnits []string
	Search    string
	After     *Key
	Limit     int
}

// Page returns the page of the people list q asks for, by staff ID, each
// as Get returns them, and whether more follow (AC-73). It reads the page
// in one statement, after a key rather than at an offset. A Limit below 1,
// or no HomeUnits, returns no one; a unit or After ID that is not a UUID
// returns an error wrapping db.ErrNotFound.
func Page(ctx context.Context, tx pgx.Tx, q PageQuery) ([]Person, bool, error) {
	for _, id := range q.HomeUnits {
		if err := db.CheckID(id); err != nil {
			return nil, false, fmt.Errorf("page people: unit: %w", err)
		}
	}
	var staffID, id *string
	if q.After != nil {
		if err := db.CheckID(q.After.ID); err != nil {
			return nil, false, fmt.Errorf("page people: after: %w", err)
		}
		staffID, id = &q.After.StaffID, &q.After.ID
	}
	if q.Limit < 1 || len(q.HomeUnits) == 0 {
		return nil, false, nil
	}
	list, err := collectPeople(tx.Query(ctx, peopleSelect+`
		WHERE h.unit_id = ANY ($1::uuid[])
		  AND ($2 = '' OR strpos(lower(p.name), lower($2)) > 0 OR strpos(lower(p.staff_id), lower($2)) > 0)
		  AND ($3::text IS NULL OR (p.staff_id, p.id) > ($3::text, $4::uuid))`+peopleOrder+`
		LIMIT $5`, q.HomeUnits, q.Search, staffID, id, q.Limit+1))
	if err != nil {
		return nil, false, fmt.Errorf("page people: %w", err)
	}
	if len(list) > q.Limit {
		return list[:q.Limit], true, nil
	}
	return list, false, nil
}

// peopleSelect and peopleOrder read people as Get returns them, by staff
// ID, around the conditions between them, on p and h, the person's home
// membership.
const (
	peopleSelect = `
		SELECT p.id::text, p.staff_id, p.name, p.track_id::text, p.rank_id::text, r.level, p.active,
		       p.erased_at IS NOT NULL, coalesce(h.unit_id::text, ''),
		       coalesce(array_agg(s.unit_id::text ORDER BY s.unit_id) FILTER (WHERE s.unit_id IS NOT NULL), '{}')
		FROM persons p
		JOIN ranks r ON r.org_id = p.org_id AND r.track_id = p.track_id AND r.id = p.rank_id
		LEFT JOIN memberships h ON h.org_id = p.org_id AND h.person_id = p.id AND h.is_home
		LEFT JOIN memberships s ON s.org_id = p.org_id AND s.person_id = p.id AND NOT s.is_home`
	peopleOrder = `
		GROUP BY p.id, p.staff_id, p.name, p.track_id, p.rank_id, r.level, p.active, p.erased_at, h.unit_id
		ORDER BY p.staff_id, p.id`
)

// listWhere returns the people for whom cond, a fixed SQL condition on p
// with args as its parameters, holds, by staff ID.
func listWhere(ctx context.Context, tx pgx.Tx, cond string, args ...any) ([]Person, error) {
	return collectPeople(tx.Query(ctx, peopleSelect+`
		WHERE `+cond+peopleOrder, args...))
}

// collectPeople returns the people of rows, read with peopleSelect.
func collectPeople(rows pgx.Rows, err error) ([]Person, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Person, error) {
		var p Person
		err := row.Scan(&p.ID, &p.StaffID, &p.Name, &p.TrackID, &p.RankID, &p.RankLevel, &p.Active, &p.Erased, &p.HomeUnitID,
			&p.SecondaryUnitIDs)
		if len(p.SecondaryUnitIDs) == 0 {
			p.SecondaryUnitIDs = nil
		}
		return p, err
	})
}

// RemoveSecondary ends person personID's secondary membership of unit
// unitID (AC-05). A person, unit or membership that is not the
// organisation's, whether another organisation's, one that exists nowhere or
// an ID that is not a UUID, returns an error wrapping db.ErrNotFound, and the
// person's home unit one wrapping ErrHomeMembership. Malformed IDs are found
// before the database is reached.
func RemoveSecondary(ctx context.Context, tx pgx.Tx, personID, unitID string) error {
	if err := db.CheckID(personID); err != nil {
		return fmt.Errorf("remove secondary unit: person: %w", err)
	}
	if err := db.CheckID(unitID); err != nil {
		return fmt.Errorf("remove secondary unit: unit: %w", err)
	}
	// The membership's is_home before the delete: nil if there is none. The
	// subquery reads the statement's snapshot, so it sees a deleted row too.
	var home *bool
	err := tx.QueryRow(ctx, `
		WITH gone AS (
			DELETE FROM memberships WHERE person_id = $1::uuid AND unit_id = $2::uuid AND NOT is_home RETURNING is_home
		)
		SELECT coalesce((SELECT is_home FROM gone),
		                (SELECT is_home FROM memberships WHERE person_id = $1::uuid AND unit_id = $2::uuid))`,
		personID, unitID).Scan(&home)
	switch {
	case err != nil:
		return fmt.Errorf("remove secondary unit: %w", err)
	case home == nil:
		return fmt.Errorf("remove secondary unit: membership: %w", db.ErrNotFound)
	case *home:
		return fmt.Errorf("remove secondary unit: %w", ErrHomeMembership)
	}
	return nil
}

// SetActive activates or deactivates person id of the organisation tx is
// scoped to (AC-05), and reports whether that changed anything. An inactive
// person cannot sign in and holds no permission. Ending their sessions, and
// checking first that the organisation keeps an Org Admin
// (rbac.CheckNotLastOrgAdmin), are the caller's. A person who is not the
// organisation's, or an ID that is not a UUID, returns an error wrapping
// db.ErrNotFound, and activating a person whose data was erased,
// ErrErased. The database records when the person was deactivated
// (persons.deactivated_at, migration 0022), which the anonymiser counts a
// year from (AC-61).
//
// The person's row stays locked until tx ends, so the state it reports is
// the one it changed. Its read locks the row FOR NO KEY UPDATE, which lets
// through the key-share lock a foreign key to the person, such as a
// notice's, takes. The UPDATE that follows locks it as FOR UPDATE does,
// though, whatever it sets: persons has a BEFORE UPDATE trigger and a
// generated key column (staff_id_key). So a caller that must then wait for
// a trade action that may tell the person something does that waiting
// first (trade.Deactivated).
func SetActive(ctx context.Context, tx pgx.Tx, id string, active bool) (bool, error) {
	if err := db.CheckID(id); err != nil {
		return false, fmt.Errorf("set active: %w", err)
	}
	var was, erased bool
	err := tx.QueryRow(ctx, "SELECT active, erased_at IS NOT NULL FROM persons WHERE id = $1::uuid FOR NO KEY UPDATE", id).
		Scan(&was, &erased)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("set active: person %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return false, fmt.Errorf("set active: %w", err)
	}
	if was == active {
		return false, nil
	}
	if active && erased {
		return false, fmt.Errorf("set active: %w", ErrErased)
	}
	if _, err := tx.Exec(ctx, "UPDATE persons SET active = $2 WHERE id = $1::uuid", id, active); err != nil {
		return false, fmt.Errorf("set active: %w", err)
	}
	return true, nil
}
