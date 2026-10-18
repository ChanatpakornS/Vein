package roster

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// Roster is a unit's roster for one month.
type Roster struct {
	ID       string
	UnitID   string
	Month    Month
	Status   Status
	Revision int
	// PublishedAt is when the roster was published; zero for a Draft.
	PublishedAt time.Time
}

// Shift is one shift of a roster.
type Shift struct {
	ID       string
	RosterID string
	UnitID   string
	// Date is the local date the shift starts on, YYYY-MM-DD.
	Date      string
	TypeID    string
	TrackID   string
	MinRankID string
	// HolderID is who is responsible for the shift now; empty for a vacancy.
	HolderID string
	// RosteredHolderID is who the roster gave the shift to.
	RosteredHolderID string
	StartsAt, EndsAt time.Time
	// Traded reports that a trade or reassignment changed the holder.
	Traded bool
	// ChangedHands reports that an approved trade or a reassignment
	// decision records the shift, so migration 0023 refuses to delete it
	// even after its holder changed again. Only Shifts reads it.
	ChangedHands bool
}

// NewShift is a shift to write: Add gives it to HolderID, as the roster
// does.
type NewShift struct {
	Date      string
	TypeID    string
	TrackID   string
	MinRankID string
	HolderID  string
	StartsAt  time.Time
	EndsAt    time.Time
}

// Errors returned by the store.
var (
	// ErrNoRoster reports a unit and month with no roster yet.
	ErrNoRoster = errors.New("the unit has no roster for this month")
	// ErrRankNotInTrack reports a minimum rank of another track than the
	// shift's.
	ErrRankNotInTrack = errors.New("the minimum rank is not of the shift's track")
	// ErrStaleRoster reports a change made from an old view of a roster:
	// another change came first, so the roster's revision is not the one
	// the change was worked out from.
	ErrStaleRoster = errors.New("the roster has changed since it was read")
	// ErrHolderChanged reports a shift handed from a holder it no longer
	// has: another change came first.
	ErrHolderChanged = errors.New("the shift's holder has changed since it was read")
	// ErrTraded reports a shift that changed hands through an approved
	// trade or an emergency reassignment, which is never removed, so that
	// its decisions and its month's trade-quota count stay (AC-63).
	ErrTraded = errors.New("the shift changed hands through a trade or a reassignment")
)

// Dates are written with to_char, which, unlike ::text, does not follow
// the session's DateStyle.
const rosterColumns = "id::text, unit_id::text, to_char(month, 'YYYY-MM-DD'), status, revision, published_at"

func scanRoster(row pgx.Row) (Roster, error) {
	var r Roster
	var month string
	var published *time.Time
	if err := row.Scan(&r.ID, &r.UnitID, &month, &r.Status, &r.Revision, &published); err != nil {
		return Roster{}, err
	}
	if published != nil {
		r.PublishedAt = *published
	}
	var err error
	if r.Month, err = ParseMonth(month[:7]); err != nil {
		return Roster{}, fmt.Errorf("roster %s has month %q: %w", r.ID, month, err)
	}
	return r, nil
}

// Find returns unit unitID's roster for month m, or ErrNoRoster. A unit ID
// that is not a UUID returns an error wrapping db.ErrNotFound.
func Find(ctx context.Context, tx pgx.Tx, unitID string, m Month) (Roster, error) {
	if err := db.CheckID(unitID); err != nil {
		return Roster{}, fmt.Errorf("roster: unit: %w", err)
	}
	r, err := scanRoster(tx.QueryRow(ctx, "SELECT "+rosterColumns+" FROM rosters WHERE unit_id = $1 AND month = $2::date",
		unitID, m.First()))
	if errors.Is(err, pgx.ErrNoRows) {
		return Roster{}, ErrNoRoster
	}
	if err != nil {
		return Roster{}, fmt.Errorf("find roster: %w", err)
	}
	return r, nil
}

// Get returns roster id, or an error wrapping db.ErrNotFound.
func Get(ctx context.Context, tx pgx.Tx, id string) (Roster, error) {
	if err := db.CheckID(id); err != nil {
		return Roster{}, fmt.Errorf("roster: %w", err)
	}
	r, err := scanRoster(tx.QueryRow(ctx, "SELECT "+rosterColumns+" FROM rosters WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Roster{}, fmt.Errorf("roster %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Roster{}, fmt.Errorf("get roster: %w", err)
	}
	return r, nil
}

// Ensure returns unit unitID's roster for month m, locked until tx ends,
// creating it as a Draft if there is none; created says whether it did. A
// unit that is not the organisation's returns an error wrapping
// db.ErrNotFound. It writes in a savepoint, so a refusal leaves tx usable.
func Ensure(ctx context.Context, tx pgx.Tx, unitID string, m Month) (r Roster, created bool, err error) {
	if err := db.CheckID(unitID); err != nil {
		return Roster{}, false, fmt.Errorf("ensure roster: unit: %w", err)
	}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, `
			INSERT INTO rosters (unit_id, month) VALUES ($1, $2::date)
			ON CONFLICT (org_id, unit_id, month) DO NOTHING`, unitID, m.First())
		if err != nil {
			return writeError(err)
		}
		created = tag.RowsAffected() == 1
		r, err = scanRoster(sp.QueryRow(ctx, "SELECT "+rosterColumns+" FROM rosters WHERE unit_id = $1 AND month = $2::date FOR UPDATE",
			unitID, m.First()))
		return err
	})
	if err != nil {
		return Roster{}, false, fmt.Errorf("ensure roster: %w", err)
	}
	return r, created, nil
}

// Touch counts a change to roster id, which the caller has made in tx from
// the roster at revision revision, and returns the roster as it now is. A
// roster at another revision returns ErrStaleRoster: another change came
// after the caller read it, and tx should be rolled back.
func Touch(ctx context.Context, tx pgx.Tx, id string, revision int) (Roster, error) {
	if err := db.CheckID(id); err != nil {
		return Roster{}, fmt.Errorf("touch roster: %w", err)
	}
	var stale bool
	r, err := scanRoster(tx.QueryRow(ctx, `
		UPDATE rosters SET revision = revision + 1 WHERE id = $1 AND revision = $2 RETURNING `+rosterColumns, id, revision))
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM rosters WHERE id = $1)", id).Scan(&stale)
		switch {
		case err != nil:
		case stale:
			return Roster{}, fmt.Errorf("touch roster %q at revision %d: %w", id, revision, ErrStaleRoster)
		default:
			return Roster{}, fmt.Errorf("roster %q: %w", id, db.ErrNotFound)
		}
	}
	if err != nil {
		return Roster{}, fmt.Errorf("touch roster: %w", err)
	}
	return r, nil
}

// Publish publishes roster id, a Draft, counting one revision, and returns
// it as it now is, with published true; a roster already published is
// returned as it is, with published false. An ID that is not the
// organisation's roster returns an error wrapping db.ErrNotFound.
//
// Publish does not compare revisions: the caller checks the revision it
// was given against the roster's while it holds the organisation's lock
// (httpapi's lockTree), which every roster write takes.
func Publish(ctx context.Context, tx pgx.Tx, id string) (r Roster, published bool, err error) {
	if err := db.CheckID(id); err != nil {
		return Roster{}, false, fmt.Errorf("publish roster: %w", err)
	}
	r, err = scanRoster(tx.QueryRow(ctx, `
		UPDATE rosters SET status = 'published', published_at = now(), revision = revision + 1
		WHERE id = $1 AND status = 'draft' RETURNING `+rosterColumns, id))
	if errors.Is(err, pgx.ErrNoRows) {
		r, err = Get(ctx, tx, id)
		return r, false, err
	}
	if err != nil {
		return Roster{}, false, fmt.Errorf("publish roster: %w", err)
	}
	return r, true, nil
}

const shiftColumns = `id::text, roster_id::text, unit_id::text, to_char(shift_date, 'YYYY-MM-DD'), shift_type_id::text, track_id::text,
	min_rank_id::text, coalesce(holder_id::text, ''), coalesce(rostered_holder_id::text, ''), starts_at, ends_at,
	traded_at IS NOT NULL`

func scanShift(row pgx.Row) (Shift, error) {
	var s Shift
	err := row.Scan(&s.ID, &s.RosterID, &s.UnitID, &s.Date, &s.TypeID, &s.TrackID, &s.MinRankID, &s.HolderID,
		&s.RosteredHolderID, &s.StartsAt, &s.EndsAt, &s.Traded)
	return s, err
}

func collectShifts(rows pgx.Rows, err error) ([]Shift, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Shift, error) { return scanShift(row) })
}

// Shifts returns roster rosterID's shifts by date, then start, then ID,
// with ChangedHands read.
func Shifts(ctx context.Context, tx pgx.Tx, rosterID string) ([]Shift, error) {
	if err := db.CheckID(rosterID); err != nil {
		return nil, fmt.Errorf("list shifts: roster: %w", err)
	}
	rows, err := tx.Query(ctx, "SELECT "+shiftColumns+`, EXISTS (SELECT 1 FROM trade_decisions d
		WHERE d.org_id = shifts.org_id AND d.shift_id = shifts.id AND d.outcome IN ('approved', 'reassigned'))
		FROM shifts WHERE roster_id = $1 ORDER BY shift_date, starts_at, id`, rosterID)
	if err != nil {
		return nil, fmt.Errorf("list shifts: %w", err)
	}
	shifts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Shift, error) {
		var s Shift
		err := row.Scan(&s.ID, &s.RosterID, &s.UnitID, &s.Date, &s.TypeID, &s.TrackID, &s.MinRankID, &s.HolderID,
			&s.RosteredHolderID, &s.StartsAt, &s.EndsAt, &s.Traded, &s.ChangedHands)
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("list shifts: %w", err)
	}
	return shifts, nil
}

// GetShift returns shift id, or an error wrapping db.ErrNotFound.
func GetShift(ctx context.Context, tx pgx.Tx, id string) (Shift, error) {
	return getShift(ctx, tx, id, false)
}

// LockShift returns shift id locked until tx ends, or an error wrapping
// db.ErrNotFound. Whoever changes a shift's holder or content locks it
// first, so a trade action that locks it sees what such a change did
// (Plan 8, D20).
//
// The lock is FOR NO KEY UPDATE: it excludes every other LockShift, and
// lets through the key-share lock a foreign key to the shift takes, such
// as a notice's. So an action that holds a listing and tells someone about
// its shift never waits on a transaction that holds the shift and waits
// for that listing. A later DELETE of the shift still takes the full lock.
func LockShift(ctx context.Context, tx pgx.Tx, id string) (Shift, error) {
	return getShift(ctx, tx, id, true)
}

// getShift returns shift id, locked (see LockShift) until tx ends when
// forUpdate is true.
func getShift(ctx context.Context, tx pgx.Tx, id string, forUpdate bool) (Shift, error) {
	if err := db.CheckID(id); err != nil {
		return Shift{}, fmt.Errorf("shift: %w", err)
	}
	q := "SELECT " + shiftColumns + " FROM shifts WHERE id = $1"
	if forUpdate {
		q += " FOR NO KEY UPDATE"
	}
	s, err := scanShift(tx.QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Shift{}, fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Shift{}, fmt.Errorf("get shift: %w", err)
	}
	return s, nil
}

// HeldBetween returns the shifts held by any of holderIDs that share a
// moment with [from, to), in every roster, by holder, then start: what a new
// shift of theirs must not overlap.
func HeldBetween(ctx context.Context, tx pgx.Tx, holderIDs []string, from, to time.Time) ([]Shift, error) {
	for _, id := range holderIDs {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("held shifts: holder: %w", err)
		}
	}
	shifts, err := collectShifts(tx.Query(ctx, "SELECT "+shiftColumns+` FROM shifts
		WHERE holder_id = ANY ($1::uuid[]) AND starts_at < $3 AND ends_at > $2
		ORDER BY holder_id, starts_at, id`, holderIDs, from, to))
	if err != nil {
		return nil, fmt.Errorf("held shifts: %w", err)
	}
	return shifts, nil
}

// Add writes shifts into roster r, each given to its holder, and returns
// them as stored, in their order. It writes in one savepoint, so a refusal
// writes none of them and leaves tx usable.
//
// It refuses, with ErrOverlap, two of shifts of one holder that share a
// moment. Each must not overlap the holder's stored shifts either, which the
// caller checks first with HeldBetween and FirstOverlap; so that no other
// write comes between that check and this one, the caller holds the
// organisation's lock (httpapi's lockTree) for all of tx (decision D1).
func Add(ctx context.Context, tx pgx.Tx, r Roster, shifts []NewShift) ([]Shift, error) {
	if len(shifts) == 0 {
		return nil, nil
	}
	if err := overlapWithin(shifts); err != nil {
		return nil, fmt.Errorf("add shifts: %w", err)
	}
	n := len(shifts)
	dates, types, tracks, ranks, holders := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	starts, ends := make([]time.Time, n), make([]time.Time, n)
	for i, s := range shifts {
		for _, id := range []string{s.TypeID, s.TrackID, s.MinRankID, s.HolderID} {
			if err := db.CheckID(id); err != nil {
				return nil, fmt.Errorf("add shifts: %w", err)
			}
		}
		if _, err := r.Month.Day(s.Date); err != nil {
			return nil, fmt.Errorf("add shifts: %w", err)
		}
		dates[i], types[i], tracks[i], ranks[i], holders[i] = s.Date, s.TypeID, s.TrackID, s.MinRankID, s.HolderID
		starts[i], ends[i] = s.StartsAt, s.EndsAt
	}
	var out []Shift
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		out, err = collectShifts(sp.Query(ctx, `
			INSERT INTO shifts (roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id,
			                    holder_id, rostered_holder_id, starts_at, ends_at)
			SELECT $1, $2, $3::date, s.d, s.t, s.tr, s.r, s.h, s.h, s.st, s.en
			FROM unnest($4::date[], $5::uuid[], $6::uuid[], $7::uuid[], $8::uuid[], $9::timestamptz[], $10::timestamptz[])
			     WITH ORDINALITY AS s(d, t, tr, r, h, st, en, n)
			ORDER BY s.n
			RETURNING `+shiftColumns,
			r.ID, r.UnitID, r.Month.First(), dates, types, tracks, ranks, holders, starts, ends))
		return writeError(err)
	})
	if err != nil {
		return nil, fmt.Errorf("add shifts: %w", err)
	}
	return out, nil
}

// Change sets every field of shift id to s. A new holder is the one the
// roster gives the shift to, so the shift no longer counts as traded. It
// writes in a savepoint, so a refusal leaves tx usable.
//
// s must not overlap the holder's other shifts, which the caller checks
// first with HeldBetween and FirstOverlap, skipping id, while it holds the
// organisation's lock (httpapi's lockTree) for all of tx, as for Add.
func Change(ctx context.Context, tx pgx.Tx, id string, s NewShift) (Shift, error) {
	for _, ref := range []string{id, s.TypeID, s.TrackID, s.MinRankID, s.HolderID} {
		if err := db.CheckID(ref); err != nil {
			return Shift{}, fmt.Errorf("change shift: %w", err)
		}
	}
	var out Shift
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		out, err = scanShift(sp.QueryRow(ctx, `
			UPDATE shifts SET shift_date = $2::date, shift_type_id = $3, track_id = $4, min_rank_id = $5,
			       rostered_holder_id = CASE WHEN holder_id IS DISTINCT FROM $6::uuid THEN $6::uuid ELSE rostered_holder_id END,
			       traded_at = CASE WHEN holder_id IS DISTINCT FROM $6::uuid THEN NULL ELSE traded_at END,
			       holder_id = $6, starts_at = $7, ends_at = $8
			WHERE id = $1 RETURNING `+shiftColumns,
			id, s.Date, s.TypeID, s.TrackID, s.MinRankID, s.HolderID, s.StartsAt, s.EndsAt))
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
		}
		return writeError(err)
	})
	if err != nil {
		return Shift{}, fmt.Errorf("change shift: %w", err)
	}
	return out, nil
}

// Hand gives shift id from its holder fromID, "" when it is vacant, to
// person holderID, as an approved trade or a reassignment does (AC-36,
// AC-40), and returns the shift as it now is: it counts as traded from at,
// and keeps its rostered holder, so that a new import recognises it and
// never changes it (AC-16). Its minimum rank and track do not change
// (AC-15). The caller checks the trade first, holding the shift's lock
// (LockShift) and the organisation's (org.LockOrg), as for Add. A shift
// whose holder is no longer fromID, because another change came first,
// returns ErrHolderChanged and is left as it is. A shift or person that is
// not the organisation's returns an error wrapping db.ErrNotFound. It
// writes in a savepoint, so a refusal leaves tx usable.
func Hand(ctx context.Context, tx pgx.Tx, id, fromID, holderID string, at time.Time) (Shift, error) {
	refs := []string{id, holderID}
	if fromID != "" {
		refs = append(refs, fromID)
	}
	for _, ref := range refs {
		if err := db.CheckID(ref); err != nil {
			return Shift{}, fmt.Errorf("hand shift: %w", err)
		}
	}
	var out Shift
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		out, err = scanShift(sp.QueryRow(ctx, `
			UPDATE shifts SET holder_id = $2, traded_at = $3
			WHERE id = $1 AND holder_id IS NOT DISTINCT FROM NULLIF($4, '')::uuid
			RETURNING `+shiftColumns, id, holderID, at, fromID))
		if !errors.Is(err, pgx.ErrNoRows) {
			return writeError(err)
		}
		var exists bool
		if err := sp.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM shifts WHERE id = $1)", id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
		}
		return fmt.Errorf("shift %q from %q: %w", id, fromID, ErrHolderChanged)
	})
	if err != nil {
		return Shift{}, fmt.Errorf("hand shift: %w", err)
	}
	return out, nil
}

// errVacancyHolder reports a vacancy given a holder: a programming error.
var errVacancyHolder = errors.New("a vacancy has no holder")

// AddVacancy adds s to roster r with no holder: a vacancy an approver
// posts (AC-32), which a trade fills. s.HolderID must be empty. A date
// outside r's month returns ErrInvalidDate, and a minimum rank of another
// track ErrRankNotInTrack. With no holder there is nothing to overlap. It
// writes in a savepoint, so a refusal leaves tx usable.
func AddVacancy(ctx context.Context, tx pgx.Tx, r Roster, s NewShift) (Shift, error) {
	if s.HolderID != "" {
		return Shift{}, fmt.Errorf("add vacancy: %w", errVacancyHolder)
	}
	for _, id := range []string{s.TypeID, s.TrackID, s.MinRankID} {
		if err := db.CheckID(id); err != nil {
			return Shift{}, fmt.Errorf("add vacancy: %w", err)
		}
	}
	if _, err := r.Month.Day(s.Date); err != nil {
		return Shift{}, fmt.Errorf("add vacancy: %w", err)
	}
	var out Shift
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		out, err = scanShift(sp.QueryRow(ctx, `
			INSERT INTO shifts (roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, starts_at, ends_at)
			VALUES ($1, $2, $3::date, $4::date, $5, $6, $7, $8, $9)
			RETURNING `+shiftColumns,
			r.ID, r.UnitID, r.Month.First(), s.Date, s.TypeID, s.TrackID, s.MinRankID, s.StartsAt, s.EndsAt))
		return writeError(err)
	})
	if err != nil {
		return Shift{}, fmt.Errorf("add vacancy: %w", err)
	}
	return out, nil
}

// overlapWithin returns an error wrapping ErrOverlap if two of shifts of
// one holder share a moment. Sorted by holder, then start, a shift overlaps
// an earlier one of its holder exactly when it starts before the latest end
// among them.
func overlapWithin(shifts []NewShift) error {
	order := make([]int, len(shifts))
	for i := range order {
		order[i] = i
	}
	holder := func(i int) string { return strings.ToLower(shifts[i].HolderID) }
	slices.SortFunc(order, func(a, b int) int {
		if c := strings.Compare(holder(a), holder(b)); c != 0 {
			return c
		}
		return shifts[a].StartsAt.Compare(shifts[b].StartsAt)
	})
	latest := -1 // of the holder's shifts so far, the one that ends last
	for k, i := range order {
		if k == 0 || holder(i) != holder(order[k-1]) {
			latest = i
			continue
		}
		if Overlap(shifts[latest].StartsAt, shifts[latest].EndsAt, shifts[i].StartsAt, shifts[i].EndsAt) {
			return fmt.Errorf("shifts %d and %d: %w", min(latest, i)+1, max(latest, i)+1, ErrOverlap)
		}
		if shifts[i].EndsAt.After(shifts[latest].EndsAt) {
			latest = i
		}
	}
	return nil
}

// Remove deletes the shifts ids name. One that is not the organisation's
// returns an error wrapping db.ErrNotFound, and one that changed hands
// through an approved trade or a reassignment ErrTraded (migration 0023);
// either way nothing is deleted.
func Remove(ctx context.Context, tx pgx.Tx, ids []string) error {
	for _, id := range ids {
		if err := db.CheckID(id); err != nil {
			return fmt.Errorf("remove shifts: %w", err)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, "DELETE FROM shifts WHERE id = ANY ($1::uuid[])", ids)
		if err != nil {
			return fmt.Errorf("remove shifts: %w", writeError(err))
		}
		if int(tag.RowsAffected()) != len(ids) {
			return fmt.Errorf("remove shifts: %w", db.ErrNotFound)
		}
		return nil
	})
}

// writeError returns the package's error for a write the tables'
// constraints refused, nil for nil, and err itself otherwise, which callers
// log and never show. The checks callers make first, with Build, back most
// of these; they refuse a write only when the checks and the schema came to
// disagree.
func writeError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.ConstraintViolated(err, "rosters_unit_fk"):
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "rosters_month_check"):
		return ErrInvalidMonth
	case db.ConstraintViolated(err, "shifts_date_in_month"):
		return ErrInvalidDate
	case db.ConstraintViolated(err, "shifts_times_check"):
		return shifttype.ErrInvalidLength
	case db.ConstraintViolated(err, "shifts_type_fk"):
		return fmt.Errorf("shift type of the track: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "shifts_min_rank_fk"):
		return ErrRankNotInTrack
	case db.ConstraintViolated(err, "shifts_holder_fk"), db.ConstraintViolated(err, "shifts_rostered_holder_fk"):
		return fmt.Errorf("person: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "shifts_roster_fk"):
		return fmt.Errorf("roster: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "rosters_org_id_fkey"), db.ConstraintViolated(err, "shifts_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "shifts_traded"):
		return ErrTraded
	}
	return err
}
