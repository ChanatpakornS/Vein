package org_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// stepState returns each step's name and whether it is done, in order.
func stepState(t *testing.T, tx pgx.Tx) []string {
	t.Helper()
	steps, err := org.Checklist(context.Background(), tx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range steps {
		state := s.Name + " open"
		if s.DoneAt != nil {
			state = s.Name + " done"
		}
		got = append(got, state)
	}
	return got
}

// AC-07: a new organisation's checklist runs tree, tracks and ranks, shift
// types, people, roles, rules, settings, all open; a step is marked done,
// keeps its first time when marked again, and can be reopened.
func TestAC07TheChecklistRecordsAndReopensSteps(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	first := time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		want := []string{"tree open", "tracks open", "shift_types open", "people open", "roles open", "rules open", "settings open"}
		if got := stepState(t, tx); !slices.Equal(got, want) {
			t.Errorf("new checklist = %v, want %v", got, want)
		}
		for _, c := range []struct {
			step        string
			done        bool
			at          time.Time
			wantChanged bool
		}{
			{"tree", true, first, true},
			{"tree", true, first.Add(time.Hour), false},
			{"people", true, first, true},
			{"people", false, first, true},
			{"people", false, first, false},
		} {
			changed, err := org.MarkStep(ctx, tx, c.step, c.done, c.at)
			if err != nil || changed != c.wantChanged {
				t.Errorf("MarkStep(%s, %v) = %v, %v, want %v", c.step, c.done, changed, err, c.wantChanged)
			}
		}
		if _, err := org.MarkStep(ctx, tx, "payroll", true, first); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("MarkStep(payroll) = %v, want db.ErrNotFound", err)
		}
		steps, err := org.Checklist(ctx, tx)
		if err != nil {
			return err
		}
		if steps[0].DoneAt == nil || !steps[0].DoneAt.Equal(first) || steps[3].DoneAt != nil {
			t.Errorf("checklist = %+v, want the tree done at %v and people open", steps, first)
		}
		return nil
	})
	other := createOrg(t, pool, "Other")
	testdb.InOrg(t, pool, other.ID, func(tx pgx.Tx) error {
		if got := stepState(t, tx); got[0] != "tree open" {
			t.Errorf("another organisation's checklist = %v, want its tree open (AC-58)", got)
		}
		return nil
	})
}
