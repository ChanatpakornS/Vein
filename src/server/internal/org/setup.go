package org

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// SetupSteps are the steps of the setup checklist, in the order an Org
// Admin takes them (AC-07). Migration 0014 allows these names only.
var SetupSteps = []string{"tree", "tracks", "shift_types", "people", "roles", "rules", "settings"}

// SetupStep is one step of the checklist and its completion state.
type SetupStep struct {
	Name string
	// DoneAt is when the step was marked done, nil while it is open.
	DoneAt *time.Time
}

// Checklist returns every step of the organisation tx is scoped to, in the
// order of SetupSteps. A new organisation's steps are all open.
func Checklist(ctx context.Context, tx pgx.Tx) ([]SetupStep, error) {
	rows, err := tx.Query(ctx, "SELECT step, done_at FROM setup_steps")
	if err != nil {
		return nil, fmt.Errorf("checklist: %w", err)
	}
	done := map[string]time.Time{}
	var step string
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&step, &at}, func() error {
		done[step] = at
		return nil
	}); err != nil {
		return nil, fmt.Errorf("checklist: %w", err)
	}
	steps := make([]SetupStep, len(SetupSteps))
	for i, name := range SetupSteps {
		steps[i].Name = name
		if at, ok := done[name]; ok {
			steps[i].DoneAt = &at
		}
	}
	return steps, nil
}

// MarkStep marks step done at at, or reopens it when done is false, and
// reports whether its state changed: marking a done step again keeps its
// first time. A name not in SetupSteps returns an error wrapping
// db.ErrNotFound before the database is reached.
func MarkStep(ctx context.Context, tx pgx.Tx, step string, done bool, at time.Time) (bool, error) {
	if !slices.Contains(SetupSteps, step) {
		return false, fmt.Errorf("setup step %q: %w", step, db.ErrNotFound)
	}
	q := "DELETE FROM setup_steps WHERE step = $1"
	args := []any{step}
	if done {
		q = "INSERT INTO setup_steps (step, done_at) VALUES ($1, $2) ON CONFLICT (org_id, step) DO NOTHING"
		args = append(args, at)
	}
	tag, err := tx.Exec(ctx, q, args...)
	if err != nil {
		return false, fmt.Errorf("mark setup step %q: %w", step, err)
	}
	return tag.RowsAffected() == 1, nil
}
