// Package track stores profession tracks and their ordered rank ladders
// (AC-03). Ranks compare only within one track.
package track

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
)

// Rank is one step of a track's ladder. The lowest rank is at
// eligibility.LowestRankLevel, and each rank above it one level higher.
type Rank struct {
	ID    string
	Name  string
	Level int
}

// Track is a profession, such as Nursing or Medicine, with its ranks in
// ascending order.
type Track struct {
	ID    string
	Name  string
	Ranks []Rank
}

// Errors returned by Create, besides db.ErrNotFound.
var (
	// ErrEmptyName reports a track or rank name with no visible character. It
	// is names.ErrEmpty, which every store returns for such a name.
	ErrEmptyName = names.ErrEmpty
	// ErrInvalidName reports a track or rank name that cannot be stored: one
	// with a NUL byte, one that is not valid UTF-8, or one longer than
	// names.MaxLength characters once trimmed. It is names.ErrInvalid.
	ErrInvalidName = names.ErrInvalid
	// ErrNoRanks reports a track given no ranks.
	ErrNoRanks = errors.New("a track needs at least one rank")
	// ErrDuplicateName reports a name another track of the organisation has.
	ErrDuplicateName = errors.New("another track of the organisation has this name")
	// ErrDuplicateRank reports two ranks of one track with the same name.
	ErrDuplicateRank = errors.New("two ranks of the track have the same name")
)

// Create adds a track with its ranks to the organisation tx is scoped to, and
// returns it with the IDs the database gave it (AC-03). rankNames run from
// the lowest rank to the highest: the first is at eligibility.LowestRankLevel,
// which eligibility relies on, the next one level higher, and so on.
//
// Names are cleaned as org.CreateOrg cleans an organisation's name, and an
// error wraps ErrEmptyName or ErrInvalidName if one cannot be used. No ranks
// returns an error wrapping ErrNoRanks; two ranks with the same name once
// cleaned, one wrapping ErrDuplicateRank; and a name another track of the
// organisation has, one wrapping ErrDuplicateName. Track names are unique
// only within one organisation. A transaction that no organisation scopes,
// or one scoped to an organisation that does not exist, returns an error
// wrapping db.ErrNotFound. No error quotes a name.
//
// The track and its ranks are written in one savepoint of tx (see
// db.InSavepoint), so every refusal leaves tx usable: nothing of the track is
// stored, and what tx did before is kept.
func Create(ctx context.Context, tx pgx.Tx, name string, rankNames []string) (Track, error) {
	name, err := names.Clean(name)
	if err != nil {
		return Track{}, fmt.Errorf("create track: track name: %w", err)
	}
	if len(rankNames) == 0 {
		return Track{}, fmt.Errorf("create track: %w", ErrNoRanks)
	}
	ranks := make([]string, len(rankNames))
	levels := make([]int, len(rankNames))
	levelOf := make(map[string]int, len(rankNames))
	for i, raw := range rankNames {
		level := eligibility.LowestRankLevel + i
		rn, err := names.Clean(raw)
		if err != nil {
			return Track{}, fmt.Errorf("create track: rank at level %d: %w", level, err)
		}
		if other, dup := levelOf[rn]; dup {
			return Track{}, fmt.Errorf("create track: ranks at levels %d and %d: %w", other, level, ErrDuplicateRank)
		}
		levelOf[rn] = level
		ranks[i], levels[i] = rn, level
	}

	t := Track{Name: name}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		// The organisation is selected, so row-level security decides whether
		// it exists: without one, or with one that does not exist, nothing is
		// selected and nothing inserted.
		err := sp.QueryRow(ctx,
			"INSERT INTO tracks (name) SELECT $1 FROM orgs WHERE id = current_org_id() RETURNING id::text", name,
		).Scan(&t.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("organisation: %w", db.ErrNotFound)
		}
		if err != nil {
			return writeError(err)
		}
		rows, err := sp.Query(ctx, `
			WITH inserted AS (
				INSERT INTO ranks (track_id, name, level)
				SELECT $1::uuid, r.name, r.level FROM unnest($2::text[], $3::integer[]) AS r(name, level)
				RETURNING id::text, name, level
			)
			SELECT id, name, level FROM inserted ORDER BY level`, t.ID, ranks, levels)
		if err != nil {
			return writeError(err)
		}
		t.Ranks, err = pgx.CollectRows(rows, scanRank)
		if err != nil {
			return writeError(err)
		}
		return nil
	})
	if err != nil {
		return Track{}, fmt.Errorf("create track: %w", err)
	}
	return t, nil
}

// List returns the tracks of the organisation tx is scoped to, by name, each
// with its ranks from the lowest to the highest. A track that has no ranks,
// which Create never stores, is listed with none. A transaction that no
// organisation scopes sees no tracks.
func List(ctx context.Context, tx pgx.Tx) ([]Track, error) {
	rows, err := tx.Query(ctx, `
		SELECT t.id::text, t.name, r.id::text, r.name, r.level
		FROM tracks t
		LEFT JOIN ranks r ON r.org_id = t.org_id AND r.track_id = t.id
		ORDER BY t.name, t.id, r.level`)
	if err != nil {
		return nil, fmt.Errorf("list tracks: %w", err)
	}
	defer rows.Close()

	var tracks []Track
	for rows.Next() {
		var trackID, trackName string
		var rankID, rankName *string
		var level *int
		if err := rows.Scan(&trackID, &trackName, &rankID, &rankName, &level); err != nil {
			return nil, fmt.Errorf("list tracks: %w", err)
		}
		if n := len(tracks); n == 0 || tracks[n-1].ID != trackID {
			tracks = append(tracks, Track{ID: trackID, Name: trackName})
		}
		if rankID != nil {
			last := &tracks[len(tracks)-1]
			last.Ranks = append(last.Ranks, Rank{ID: *rankID, Name: *rankName, Level: *level})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tracks: %w", err)
	}
	return tracks, nil
}

func scanRank(row pgx.CollectableRow) (Rank, error) {
	var r Rank
	err := row.Scan(&r.ID, &r.Name, &r.Level)
	return r, err
}

// writeError returns the package's error for a write to tracks or ranks that
// one of their constraints refused, and err itself for any other failure. It
// does not pass the database's error on, because its detail repeats the row's
// values, such as a name. Most of these constraints back a check Create makes
// first, in Go; they refuse a write only if a concurrent transaction got in
// between, as for a track name, or if the check and the schema came to
// disagree.
func writeError(err error) error {
	switch {
	case db.ConstraintViolated(err, "tracks_name_unique"):
		return ErrDuplicateName
	case db.ConstraintViolated(err, "ranks_name_unique"):
		return ErrDuplicateRank
	case db.ConstraintViolated(err, "tracks_name_check"), db.ConstraintViolated(err, "ranks_name_check"):
		return ErrEmptyName
	case db.ConstraintViolated(err, "tracks_name_length"), db.ConstraintViolated(err, "ranks_name_length"):
		return ErrInvalidName
	case db.ConstraintViolated(err, "tracks_org_id_fkey"):
		// The organisation was deleted between the read and the write.
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
