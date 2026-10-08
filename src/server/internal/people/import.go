package people

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Import is what importing a staff list will do (AC-05): each entry either
// creates a person with their home membership, updates the person whose
// staff ID it names, compared as StaffIDKey compares them, or leaves that
// person as they are.
type Import struct {
	Created   []NewPerson
	Updated   []Update
	Unchanged int
}

// Update is one person an import changes: their name, track, rank or home
// unit. After keeps the person's stored staff ID, whatever case the list
// typed it in.
type Update struct {
	ID            string
	Before, After NewPerson
}

// PlanImport returns what importing list into the organisation tx is
// scoped to will do. The entries are clean and their IDs the organisation's
// own, as staffimport.Resolve returns them, with no staff ID twice; nothing
// is written. It locks every person it reads, and their home membership,
// until tx ends, so no concurrent change is lost to a plan made before it.
func PlanImport(ctx context.Context, tx pgx.Tx, list []NewPerson) (Import, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id::text, p.staff_id, p.name, p.track_id::text, p.rank_id::text, m.unit_id::text
		FROM persons p
		JOIN memberships m ON m.org_id = p.org_id AND m.person_id = p.id AND m.is_home
		FOR UPDATE OF p, m`)
	if err != nil {
		return Import{}, fmt.Errorf("plan import: %w", err)
	}
	type stored struct {
		id string
		NewPerson
	}
	existing, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stored, error) {
		var s stored
		err := row.Scan(&s.id, &s.StaffID, &s.Name, &s.TrackID, &s.RankID, &s.HomeUnitID)
		return s, err
	})
	if err != nil {
		return Import{}, fmt.Errorf("plan import: %w", err)
	}
	byKey := make(map[string]stored, len(existing))
	for _, s := range existing {
		byKey[StaffIDKey(s.StaffID)] = s
	}
	var im Import
	for _, p := range list {
		s, found := byKey[StaffIDKey(p.StaffID)]
		switch {
		case !found:
			im.Created = append(im.Created, p)
		case s.Name == p.Name && s.TrackID == p.TrackID && s.RankID == p.RankID && s.HomeUnitID == p.HomeUnitID:
			im.Unchanged++
		default:
			p.StaffID = s.StaffID
			im.Updated = append(im.Updated, Update{ID: s.id, Before: s.NewPerson, After: p})
		}
	}
	return im, nil
}

// ApplyImport writes im, which PlanImport returned in the same transaction,
// and returns the IDs of the people it created, in im.Created's order. A
// person whose home unit changes leaves any secondary membership of the new
// home unit, which becomes their home. It writes in one savepoint, so a
// refusal leaves tx usable and writes nothing: a staff ID another
// transaction has taken since returns an error wrapping ErrDuplicateStaffID.
func ApplyImport(ctx context.Context, tx pgx.Tx, im Import) ([]string, error) {
	var created []string
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		if created, err = insertAll(ctx, sp, im.Created); err != nil {
			return err
		}
		return updateAll(ctx, sp, im.Updated)
	})
	if err != nil {
		return nil, fmt.Errorf("apply import: %w", err)
	}
	return created, nil
}

// insertAll adds people with their home memberships, in two statements; the
// deferred persons_home_required finds every person with a home at commit.
func insertAll(ctx context.Context, tx pgx.Tx, list []NewPerson) ([]string, error) {
	if len(list) == 0 {
		return nil, nil
	}
	staffIDs, nms, tracks, ranks, homes := columnsOf(list)
	rows, err := tx.Query(ctx, `
		INSERT INTO persons (staff_id, name, track_id, rank_id)
		SELECT * FROM unnest($1::text[], $2::text[], $3::uuid[], $4::uuid[])
		RETURNING staff_id, id::text`, staffIDs, nms, tracks, ranks)
	if err != nil {
		return nil, writeError(err)
	}
	idOf := map[string]string{}
	var staffID, id string
	if _, err := pgx.ForEachRow(rows, []any{&staffID, &id}, func() error { idOf[staffID] = id; return nil }); err != nil {
		return nil, writeError(err)
	}
	ids, err := idsInOrder(list, idOf)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO memberships (person_id, unit_id, is_home)
		SELECT person_id, unit_id, true FROM unnest($1::uuid[], $2::uuid[]) AS m(person_id, unit_id)`, ids, homes); err != nil {
		return nil, writeError(err)
	}
	return ids, nil
}

// idsInOrder returns the ID idOf holds for each entry of list, by staff ID,
// in list's order. An entry with none returns an error, which names its
// place in list and not its staff ID.
func idsInOrder(list []NewPerson, idOf map[string]string) ([]string, error) {
	ids := make([]string, len(list))
	for i, p := range list {
		id, ok := idOf[p.StaffID]
		if !ok {
			return nil, fmt.Errorf("insert people: no ID returned for entry %d of %d", i+1, len(list))
		}
		ids[i] = id
	}
	return ids, nil
}

// updateAll changes people's names, tracks, ranks and home units.
func updateAll(ctx context.Context, tx pgx.Tx, updates []Update) error {
	if len(updates) == 0 {
		return nil
	}
	after := make([]NewPerson, len(updates))
	ids := make([]string, len(updates))
	for i, u := range updates {
		after[i], ids[i] = u.After, u.ID
	}
	_, nms, tracks, ranks, homes := columnsOf(after)
	for _, sql := range []string{`
		UPDATE persons p SET name = u.name, track_id = u.track_id, rank_id = u.rank_id
		FROM unnest($1::uuid[], $2::text[], $3::uuid[], $4::uuid[], $5::uuid[]) AS u(id, name, track_id, rank_id, home)
		WHERE p.id = u.id`, `
		DELETE FROM memberships m
		USING unnest($1::uuid[], $2::text[], $3::uuid[], $4::uuid[], $5::uuid[]) AS u(id, name, track_id, rank_id, home)
		WHERE m.person_id = u.id AND m.unit_id = u.home AND NOT m.is_home`, `
		UPDATE memberships m SET unit_id = u.home
		FROM unnest($1::uuid[], $2::text[], $3::uuid[], $4::uuid[], $5::uuid[]) AS u(id, name, track_id, rank_id, home)
		WHERE m.person_id = u.id AND m.is_home AND m.unit_id <> u.home`,
	} {
		if _, err := tx.Exec(ctx, sql, ids, nms, tracks, ranks, homes); err != nil {
			return writeError(err)
		}
	}
	return nil
}

func columnsOf(list []NewPerson) (staffIDs, nms, tracks, ranks, homes []string) {
	for _, p := range list {
		staffIDs = append(staffIDs, p.StaffID)
		nms = append(nms, p.Name)
		tracks = append(tracks, p.TrackID)
		ranks = append(ranks, p.RankID)
		homes = append(homes, p.HomeUnitID)
	}
	return staffIDs, nms, tracks, ranks, homes
}
