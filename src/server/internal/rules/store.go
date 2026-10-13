package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// quotaJSON is a Quota as rule_settings.quotas stores it.
type quotaJSON struct {
	Codes []string `json:"codes"`
	Max   int      `json:"max"`
}

// TrackProfile returns the defaults track trackID starts from, of the
// organisation tx is scoped to. Another organisation's track, an unknown
// ID and one that is not a UUID return an error wrapping db.ErrNotFound.
func TrackProfile(ctx context.Context, tx pgx.Tx, trackID string) (Profile, error) {
	if err := db.CheckID(trackID); err != nil {
		return "", fmt.Errorf("track: %w", err)
	}
	var p Profile
	err := tx.QueryRow(ctx, "SELECT rule_defaults FROM tracks WHERE id = $1::uuid", trackID).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("track %q: %w", trackID, db.ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("track profile: %w", err)
	}
	return p, nil
}

// SetTrackProfile sets the defaults track trackID starts from (AC-44) and
// returns the ones it replaces. A profile that is not one of Profiles
// returns ErrInvalidProfile before the database is reached; another
// organisation's track, an unknown ID and one that is not a UUID, an error
// wrapping db.ErrNotFound. It reads and writes the track in one statement
// that locks its row, so it needs no organisation lock, and what it returns
// is the profile it replaced even when another change committed while it
// waited. It writes in a savepoint, so a refusal leaves tx usable.
func SetTrackProfile(ctx context.Context, tx pgx.Tx, trackID string, p Profile) (Profile, error) {
	if !p.Valid() {
		return "", ErrInvalidProfile
	}
	if err := db.CheckID(trackID); err != nil {
		return "", fmt.Errorf("track: %w", err)
	}
	var before Profile
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		return sp.QueryRow(ctx, `
			UPDATE tracks t SET rule_defaults = $2
			FROM (SELECT id, rule_defaults FROM tracks WHERE id = $1::uuid FOR UPDATE) o
			WHERE t.id = o.id
			RETURNING o.rule_defaults`, trackID, string(p)).Scan(&before)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("track %q: %w", trackID, db.ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("set track profile: %w", err)
	}
	return before, nil
}

// Rows returns every rule set for track trackID, of the organisation tx is
// scoped to, by unit, then rule. A track of another organisation has none.
func Rows(ctx context.Context, tx pgx.Tx, trackID string) ([]Row, error) {
	if err := db.CheckID(trackID); err != nil {
		return nil, fmt.Errorf("track: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT `+rowColumns+`
		FROM rule_settings WHERE track_id = $1::uuid ORDER BY unit_id, rule`, trackID)
	if err != nil {
		return nil, fmt.Errorf("rule settings: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Row, error) { return scanRow(row) })
	if err != nil {
		return nil, fmt.Errorf("rule settings: %w", err)
	}
	return out, nil
}

// rowColumns are the columns of rule_settings scanRow reads, in its order.
const rowColumns = `unit_id::text, rule, coalesce(severity, ''), coalesce(limit_value, 0), quotas, coalesce(enabled, false), locked`

// scanRow reads one row of rowColumns.
func scanRow(row pgx.Row) (Row, error) {
	var r Row
	var quotas []byte
	if err := row.Scan(&r.UnitID, &r.Rule, &r.Setting.Severity, &r.Setting.Limit, &quotas, &r.Setting.On, &r.Locked); err != nil {
		return Row{}, err
	}
	if quotas != nil {
		var qs []quotaJSON
		if err := json.Unmarshal(quotas, &qs); err != nil {
			return Row{}, fmt.Errorf("quotas: %w", err)
		}
		for _, q := range qs {
			r.Setting.Quotas = append(r.Setting.Quotas, Quota(q))
		}
	}
	return r, nil
}

// Set stores r for track trackID, replacing any row the unit had for the
// rule, and returns the row it replaces, or nil (AC-43). The setting is
// validated first (Validate). A unit tree does not hold, and a track of
// another organisation, return an error wrapping db.ErrNotFound; a rule a
// unit above r.UnitID locked for the track, ErrLockedAbove. So that no
// other change comes between the check of the locks and the write, Set
// takes the organisation's lock (org.LockOrg) itself before it reads the
// rows; the caller must read tree after taking that lock too (httpapi's
// lockTree), or it may check a unit against a parent it no longer has. It
// writes in a savepoint, so a refusal leaves tx usable.
func Set(ctx context.Context, tx pgx.Tx, tree *org.Tree, trackID string, r Row) (*Row, error) {
	set, err := Validate(r.Rule, r.Setting)
	if err != nil {
		return nil, err
	}
	r.Setting = set
	path, err := pathTo(tree, r.UnitID)
	if err != nil {
		return nil, fmt.Errorf("unit: %w: %w", db.ErrNotFound, err)
	}
	if err := org.LockOrg(ctx, tx); err != nil {
		return nil, err
	}
	rows, err := Rows(ctx, tx, trackID)
	if err != nil {
		return nil, err
	}
	var before *Row
	for _, x := range rows {
		if x.Rule != r.Rule {
			continue
		}
		if x.UnitID == r.UnitID {
			before = &x
			continue
		}
		for _, u := range path[:len(path)-1] {
			if x.UnitID == u && x.Locked {
				return nil, ErrLockedAbove
			}
		}
	}
	var severity, limit, quotas, enabled any
	switch {
	case r.Rule.Toggle():
		enabled = set.On
	case r.Rule == TypeQuota:
		qs := make([]quotaJSON, len(set.Quotas))
		for i, q := range set.Quotas {
			qs[i] = quotaJSON(q)
		}
		b, err := json.Marshal(qs)
		if err != nil {
			return nil, fmt.Errorf("quotas: %w", err)
		}
		severity, quotas = string(set.Severity), b
	default:
		severity, limit = string(set.Severity), set.Limit
	}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO rule_settings (track_id, unit_id, rule, severity, limit_value, quotas, enabled, locked)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (org_id, track_id, unit_id, rule) DO UPDATE SET severity = EXCLUDED.severity,
				limit_value = EXCLUDED.limit_value, quotas = EXCLUDED.quotas, enabled = EXCLUDED.enabled, locked = EXCLUDED.locked`,
			trackID, r.UnitID, string(r.Rule), severity, limit, quotas, enabled, r.Locked)
		return err
	})
	if err != nil {
		return nil, writeError(err)
	}
	return before, nil
}

// Clear deletes the row unit unitID has for rule of track trackID, so the
// unit inherits it again, and returns the row it deleted, or nil when it had
// none. It takes the organisation's lock (org.LockOrg), as Set does, and
// deletes and reads the row in one statement, so what it returns is the row
// it deleted even when a Set committed while it waited. It writes in a
// savepoint, so a refusal leaves tx usable.
func Clear(ctx context.Context, tx pgx.Tx, trackID, unitID string, rule Rule) (*Row, error) {
	if !rule.Known() {
		return nil, fmt.Errorf("%w: %q", ErrUnknownRule, rule)
	}
	if err := db.CheckID(trackID); err != nil {
		return nil, fmt.Errorf("track: %w", err)
	}
	if err := db.CheckID(unitID); err != nil {
		return nil, fmt.Errorf("unit: %w", err)
	}
	if err := org.LockOrg(ctx, tx); err != nil {
		return nil, err
	}
	var before Row
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		before, err = scanRow(sp.QueryRow(ctx, `
			DELETE FROM rule_settings WHERE track_id = $1::uuid AND unit_id = $2::uuid AND rule = $3
			RETURNING `+rowColumns, trackID, unitID, string(rule)))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clear rule setting: %w", err)
	}
	return &before, nil
}

// writeError returns the package's error for a write to rule_settings that
// one of its constraints refused, and err itself otherwise, which callers
// log and never show.
func writeError(err error) error {
	switch {
	case db.ConstraintViolated(err, "rule_settings_track_fk"):
		return fmt.Errorf("track: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "rule_settings_unit_fk"):
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "rule_settings_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return fmt.Errorf("set rule setting: %w", err)
}
