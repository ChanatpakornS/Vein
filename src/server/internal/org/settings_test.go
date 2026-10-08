package org_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-08: a new organisation's trade cutoff is 24 hours and its language
// Thai; an Org Admin changes both, within their bounds.
func TestAC08SettingsDefaultsAndChanges(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		s, err := org.GetSettings(ctx, tx)
		if err == nil && s != (org.Settings{TradeCutoffHours: 24, DefaultLanguage: "th"}) {
			t.Errorf("new organisation's settings = %+v, want 24 hours and th", s)
		}
		return err
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, c := range []struct {
			in   org.Settings
			want error
		}{
			{org.Settings{TradeCutoffHours: 0, DefaultLanguage: "th"}, org.ErrInvalidCutoff},
			{org.Settings{TradeCutoffHours: 721, DefaultLanguage: "th"}, org.ErrInvalidCutoff},
			{org.Settings{TradeCutoffHours: 12, DefaultLanguage: "fr"}, org.ErrInvalidLanguage},
		} {
			if err := org.UpdateSettings(ctx, tx, c.in); !errors.Is(err, c.want) {
				t.Errorf("UpdateSettings(%+v) = %v, want %v", c.in, err, c.want)
			}
		}
		return org.UpdateSettings(ctx, tx, org.Settings{TradeCutoffHours: 720, DefaultLanguage: "en"})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		s, err := org.GetSettings(ctx, tx)
		if err == nil && s != (org.Settings{TradeCutoffHours: 720, DefaultLanguage: "en"}) {
			t.Errorf("settings = %+v, want 720 hours and en", s)
		}
		return err
	})
}

// AC-58: settings are read and written only in a transaction scoped to an
// organisation, and only that organisation's.
func TestAC58SettingsAreTheOrganisationsOwn(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := createOrg(t, pool, "A"), createOrg(t, pool, "B")
	testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
		return org.UpdateSettings(ctx, tx, org.Settings{TradeCutoffHours: 6, DefaultLanguage: "en"})
	})
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		s, err := org.GetSettings(ctx, tx)
		if err == nil && s.TradeCutoffHours != 24 {
			t.Errorf("B's settings = %+v, want its own defaults", s)
		}
		return err
	})
	if err := testdb.InOrgRolledBack(t, pool, "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01", func(tx pgx.Tx) error {
		return org.UpdateSettings(ctx, tx, org.Settings{TradeCutoffHours: 6, DefaultLanguage: "en"})
	}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("an organisation that does not exist = %v, want ErrNotFound", err)
	}
}

// AC-08: LockSettings holds the organisation's row until the transaction
// ends, so a second writer waits; an organisation that does not exist is
// not found.
func TestAC08LockSettingsSerialisesWriters(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	locked, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			if err := org.LockSettings(ctx, tx); err != nil {
				close(locked)
				return err
			}
			close(locked)
			<-release
			return org.UpdateSettings(ctx, tx, org.Settings{TradeCutoffHours: 48, DefaultLanguage: "th"})
		})
	}()
	<-locked
	second := make(chan org.Settings, 1)
	go func() {
		var s org.Settings
		// A failure leaves s zero, which the test reports.
		_ = db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			if err := org.LockSettings(ctx, tx); err != nil {
				return err
			}
			var err error
			s, err = org.GetSettings(ctx, tx)
			return err
		})
		second <- s
	}()
	select {
	case s := <-second:
		t.Errorf("the second writer did not wait: read %+v", s)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if s := <-second; s.TradeCutoffHours != 48 {
		t.Errorf("the second writer read %+v, want the first's change", s)
	}
	if err := testdb.InOrgRolledBack(t, pool, "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01", func(tx pgx.Tx) error {
		return org.LockSettings(ctx, tx)
	}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("an organisation that does not exist = %v, want ErrNotFound", err)
	}
}
