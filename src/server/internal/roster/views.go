package roster

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// The listing views (AC-18 to AC-21) show shifts outside a roster's grid: a
// person's own across every unit, a day of their units, and one shift. Each
// shows only shifts of published rosters: a Draft is its Roster Managers'
// alone (Plan 4, decision D14), its holders' own shifts included.

// MaxRangeDays is the most days HeldBy covers at once: six weeks, a month's
// calendar with the days around it.
const MaxRangeDays = 42

// ErrInvalidRange reports a range of dates that ends before it starts, or
// that covers more than MaxRangeDays days.
var ErrInvalidRange = errors.New("a range of dates ends on or after its start and covers at most 42 days")

// ParseDate reads a date written YYYY-MM-DD, from 2000-01-01 to
// 2099-12-31, the dates a roster may hold, or returns ErrInvalidDate.
func ParseDate(s string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.Year() < FirstYear || t.Year() > LastYear {
		return time.Time{}, ErrInvalidDate
	}
	return t, nil
}

// Listed is a shift as a listing view shows it, with its holder's name,
// empty for a vacancy.
type Listed struct {
	Shift
	HolderName string
}

// listed selects shiftColumns and the holder's name from the shifts of
// published rosters, as the table s, for the conditions that follow it.
const listed = `SELECT ` + shiftColumns + `, holder_name FROM (
	SELECT s.*, coalesce(p.name, '') AS holder_name
	FROM shifts s
	JOIN rosters r ON r.org_id = s.org_id AND r.id = s.roster_id AND r.status = 'published'
	LEFT JOIN persons p ON p.org_id = s.org_id AND p.id = s.holder_id) AS s `

func collectListed(rows pgx.Rows, err error) ([]Listed, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listed, error) {
		var l Listed
		err := row.Scan(&l.ID, &l.RosterID, &l.UnitID, &l.Date, &l.TypeID, &l.TrackID, &l.MinRankID, &l.HolderID,
			&l.RosteredHolderID, &l.StartsAt, &l.EndsAt, &l.Traded, &l.HolderName)
		return l, err
	})
}

// CheckRange checks a range of dates from from to to, both YYYY-MM-DD and
// inclusive, as the listing views take it: a malformed date returns an
// error wrapping ErrInvalidDate, and a range that ends before it starts or
// covers more than MaxRangeDays days, one wrapping ErrInvalidRange.
func CheckRange(from, to string) error {
	first, err := ParseDate(from)
	if err != nil {
		return fmt.Errorf("from: %w", err)
	}
	last, err := ParseDate(to)
	if err != nil {
		return fmt.Errorf("to: %w", err)
	}
	if last.Before(first) || last.Sub(first) >= MaxRangeDays*24*time.Hour {
		return fmt.Errorf("from %s to %s: %w", from, to, ErrInvalidRange)
	}
	return nil
}

// HeldBy returns person personID's shifts in published rosters of any unit
// whose dates are from from to to, both YYYY-MM-DD and inclusive, by start,
// then ID (AC-18, AC-19). A malformed date returns ErrInvalidDate, and a
// range that ends before it starts or covers more than MaxRangeDays days,
// ErrInvalidRange. A person ID that is not a UUID returns an error wrapping
// db.ErrNotFound.
func HeldBy(ctx context.Context, tx pgx.Tx, personID, from, to string) ([]Listed, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, fmt.Errorf("held shifts: person: %w", err)
	}
	if err := CheckRange(from, to); err != nil {
		return nil, fmt.Errorf("held shifts: %w", err)
	}
	shifts, err := collectListed(tx.Query(ctx, listed+`
		WHERE holder_id = $1 AND shift_date BETWEEN $2::date AND $3::date
		ORDER BY starts_at, id`, personID, from, to))
	if err != nil {
		return nil, fmt.Errorf("held shifts: %w", err)
	}
	return shifts, nil
}

// OnDay returns the shifts dated date, YYYY-MM-DD, in the published rosters
// of the units unitIDs names, by start, then holder's name, then ID: a
// day's roster of a person's units (AC-20). A malformed date returns
// ErrInvalidDate; a unit ID that is not a UUID, an error wrapping
// db.ErrNotFound.
func OnDay(ctx context.Context, tx pgx.Tx, unitIDs []string, date string) ([]Listed, error) {
	for _, id := range unitIDs {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("shifts on a day: unit: %w", err)
		}
	}
	if _, err := ParseDate(date); err != nil {
		return nil, fmt.Errorf("shifts on a day: %w", err)
	}
	shifts, err := collectListed(tx.Query(ctx, listed+`
		WHERE unit_id = ANY ($1::uuid[]) AND shift_date = $2::date
		ORDER BY starts_at, holder_name, id`, unitIDs, date))
	if err != nil {
		return nil, fmt.Errorf("shifts on a day: %w", err)
	}
	return shifts, nil
}

// ListedIn returns those of shifts ids that are in published rosters, by
// start, then ID: the shifts of listings a person may see (AC-18 to
// AC-20, Plan 8). An ID that is not a UUID returns an error wrapping
// db.ErrNotFound.
func ListedIn(ctx context.Context, tx pgx.Tx, ids []string) ([]Listed, error) {
	for _, id := range ids {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("listed shifts: %w", err)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	shifts, err := collectListed(tx.Query(ctx, listed+`WHERE id = ANY ($1::uuid[]) ORDER BY starts_at, id`, ids))
	if err != nil {
		return nil, fmt.Errorf("listed shifts: %w", err)
	}
	return shifts, nil
}
