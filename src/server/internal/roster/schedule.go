package roster

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Scheduled is a shift of a published roster as the rule engine reads it
// (AC-42): with its type's code and its minimum rank's level.
type Scheduled struct {
	Shift
	Code         string
	MinRankLevel int
}

// scheduled selects shiftColumns, the type's code and the minimum rank's
// level from the shifts of published rosters, as the table s, for the
// conditions that follow it.
const scheduled = `SELECT ` + shiftColumns + `, code, min_rank_level FROM (
	SELECT s.*, t.code, k.level AS min_rank_level
	FROM shifts s
	JOIN rosters r ON r.org_id = s.org_id AND r.id = s.roster_id AND r.status = 'published'
	JOIN shift_types t ON t.org_id = s.org_id AND t.id = s.shift_type_id
	JOIN ranks k ON k.org_id = s.org_id AND k.track_id = s.track_id AND k.id = s.min_rank_id) AS s `

func scanScheduled(row pgx.Row) (Scheduled, error) {
	var s Scheduled
	err := row.Scan(&s.ID, &s.RosterID, &s.UnitID, &s.Date, &s.TypeID, &s.TrackID, &s.MinRankID, &s.HolderID,
		&s.RosteredHolderID, &s.StartsAt, &s.EndsAt, &s.Traded, &s.Code, &s.MinRankLevel)
	return s, err
}

// GetScheduled returns shift id of a published roster (AC-42, D9). A shift
// of a Draft reads as missing, as a shift of another organisation, an
// unknown ID and one that is not a UUID do: an error wrapping
// db.ErrNotFound.
func GetScheduled(ctx context.Context, tx pgx.Tx, id string) (Scheduled, error) {
	if err := db.CheckID(id); err != nil {
		return Scheduled{}, fmt.Errorf("shift: %w", err)
	}
	s, err := scanScheduled(tx.QueryRow(ctx, scheduled+"WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Scheduled{}, fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Scheduled{}, fmt.Errorf("get scheduled shift: %w", err)
	}
	return s, nil
}

// ScheduleOf returns the shifts of published rosters, of every unit, that
// person personID holds and that share a moment with [from, to), by start,
// then ID: the schedule the rules run on (AC-42, D9). Shifts of Drafts are
// not in it. A person ID that is not a UUID returns an error wrapping
// db.ErrNotFound.
func ScheduleOf(ctx context.Context, tx pgx.Tx, personID string, from, to time.Time) ([]Scheduled, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, fmt.Errorf("schedule: person: %w", err)
	}
	rows, err := tx.Query(ctx, scheduled+`WHERE holder_id = $1 AND starts_at < $3 AND ends_at > $2
		ORDER BY starts_at, id`, personID, from, to)
	if err != nil {
		return nil, fmt.Errorf("schedule: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Scheduled, error) { return scanScheduled(row) })
	if err != nil {
		return nil, fmt.Errorf("schedule: %w", err)
	}
	return out, nil
}

// ScheduledIn returns those of shifts ids that are in published rosters, by
// lower-cased ID, in one read: the shifts a check of many reads at once
// (AC-74). A shift of a Draft or of another organisation, and an unknown
// ID, is left out, as GetScheduled finds none; an ID that is not a UUID
// returns an error wrapping db.ErrNotFound.
func ScheduledIn(ctx context.Context, tx pgx.Tx, ids []string) (map[string]Scheduled, error) {
	for _, id := range ids {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("scheduled shifts: %w", err)
		}
	}
	out := make(map[string]Scheduled, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, scheduled+"WHERE id = ANY ($1::uuid[])", ids)
	if err != nil {
		return nil, fmt.Errorf("scheduled shifts: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Scheduled, error) { return scanScheduled(row) })
	if err != nil {
		return nil, fmt.Errorf("scheduled shifts: %w", err)
	}
	for _, s := range list {
		out[strings.ToLower(s.ID)] = s
	}
	return out, nil
}

// SchedulesOf returns ScheduleOf for each of personIDs, by lower-cased
// person ID, in one read (AC-74): a person with no shift in [from, to) is
// not in it. A person ID that is not a UUID returns an error wrapping
// db.ErrNotFound.
func SchedulesOf(ctx context.Context, tx pgx.Tx, personIDs []string, from, to time.Time) (map[string][]Scheduled, error) {
	for _, id := range personIDs {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("schedules: person: %w", err)
		}
	}
	out := map[string][]Scheduled{}
	if len(personIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, scheduled+`WHERE holder_id = ANY ($1::uuid[]) AND starts_at < $3 AND ends_at > $2
		ORDER BY starts_at, id`, personIDs, from, to)
	if err != nil {
		return nil, fmt.Errorf("schedules: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Scheduled, error) { return scanScheduled(row) })
	if err != nil {
		return nil, fmt.Errorf("schedules: %w", err)
	}
	for _, s := range list {
		k := strings.ToLower(s.HolderID)
		out[k] = append(out[k], s)
	}
	return out, nil
}
