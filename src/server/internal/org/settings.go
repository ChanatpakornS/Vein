package org

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Settings are an organisation's own choices (AC-08).
type Settings struct {
	// TradeCutoffHours is how long before a shift starts trading on it
	// stops.
	TradeCutoffHours int
	// DefaultLanguage is the app's language until a person picks one: th or
	// en.
	DefaultLanguage string
}

// The bounds and defaults of Settings, as migration 0013 sets them.
const (
	DefaultTradeCutoffHours = 24
	MaxTradeCutoffHours     = 720
	DefaultLanguage         = "th"
)

// Languages are the languages the app speaks.
var Languages = []string{"th", "en"}

// Errors returned by UpdateSettings.
var (
	ErrInvalidCutoff   = errors.New("the trade cutoff is 1 to 720 hours")
	ErrInvalidLanguage = errors.New("the language is th or en")
)

// GetSettings returns the settings of the organisation tx is scoped to, or
// an error wrapping db.ErrNotFound without one.
func GetSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	var s Settings
	err := tx.QueryRow(ctx, "SELECT trade_cutoff_hours, default_language FROM orgs WHERE id = current_org_id()").
		Scan(&s.TradeCutoffHours, &s.DefaultLanguage)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, fmt.Errorf("settings: %w", db.ErrNotFound)
	}
	if err != nil {
		return Settings{}, fmt.Errorf("get settings: %w", err)
	}
	return s, nil
}

// LockSettings locks the row of the organisation tx is scoped to until tx
// ends, so that a change to its settings or LINE channel reads the values
// it replaces with no other change in between. An organisation that does
// not exist returns an error wrapping db.ErrNotFound.
func LockSettings(ctx context.Context, tx pgx.Tx) error {
	var one int
	err := tx.QueryRow(ctx, "SELECT 1 FROM orgs WHERE id = current_org_id() FOR UPDATE").Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("settings: %w", db.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("lock settings: %w", err)
	}
	return nil
}

// UpdateSettings sets the settings of the organisation tx is scoped to. A
// cutoff outside 1 to MaxTradeCutoffHours returns ErrInvalidCutoff, and a
// language not in Languages ErrInvalidLanguage, before the database is
// reached. It writes in a savepoint, so a refusal leaves tx usable.
func UpdateSettings(ctx context.Context, tx pgx.Tx, s Settings) error {
	if s.TradeCutoffHours < 1 || s.TradeCutoffHours > MaxTradeCutoffHours {
		return ErrInvalidCutoff
	}
	if !slices.Contains(Languages, s.DefaultLanguage) {
		return ErrInvalidLanguage
	}
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, "UPDATE orgs SET trade_cutoff_hours = $1, default_language = $2 WHERE id = current_org_id()",
			s.TradeCutoffHours, s.DefaultLanguage)
		if err != nil {
			return fmt.Errorf("update settings: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("settings: %w", db.ErrNotFound)
		}
		return nil
	})
}
