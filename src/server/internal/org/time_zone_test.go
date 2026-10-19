package org_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-66: an organisation's time zone is an IANA zone. It is created in the
// zone it is given, or in Asia/Bangkok; any other zone is refused, to the
// app and to the schema owner writing it directly, and refusing it creates
// nothing.
func TestAC66AnOrganisationsTimeZoneIsAnIANAZone(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	t.Run("AC-66/an organisation is created in the zone it is given", func(t *testing.T) {
		o, err := org.Create(ctx, pool, org.NewOrg{Name: "Tokyo Hospital", Slug: newSlug(t), TimeZone: "Asia/Tokyo"})
		if err != nil || o.TimeZone != "Asia/Tokyo" {
			t.Errorf("Create = %+v, %v; want Asia/Tokyo", o, err)
		}
	})
	t.Run("AC-66/without one it is in Asia/Bangkok", func(t *testing.T) {
		o, err := org.Create(ctx, pool, org.NewOrg{Name: "Siam Hospital", Slug: newSlug(t)})
		if err != nil || o.TimeZone != org.DefaultTimeZone || org.DefaultTimeZone != "Asia/Bangkok" {
			t.Errorf("Create = %+v, %v; want Asia/Bangkok", o, err)
		}
	})
	for _, zone := range []string{"Mars/Olympus_Mons", "UTC+7", "ICT", "asia/bangkok", " Asia/Bangkok", "Local"} {
		t.Run("AC-66/the app is refused "+zone, func(t *testing.T) {
			slug := newSlug(t)
			if _, err := org.Create(ctx, pool, org.NewOrg{Name: "Nowhere", Slug: slug, TimeZone: zone}); !errors.Is(err, org.ErrInvalidTimeZone) {
				t.Errorf("Create = %v, want ErrInvalidTimeZone", err)
			}
			if _, err := org.IDBySlug(ctx, pool, slug); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("an organisation at %s exists after the refusal (%v)", slug, err)
			}
		})
	}
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Owner's Hospital", Slug: newSlug(t)})
	if err != nil {
		t.Fatal(err)
	}
	admin := testdb.Admin(t)
	for _, c := range []struct{ name, stmt, zone string }{
		{"the schema owner is refused a zone it does not know", "UPDATE orgs SET time_zone = $2 WHERE id = $1", "Mars/Olympus_Mons"},
		{"the schema owner is refused a new organisation in one", "INSERT INTO orgs (id, name, time_zone) VALUES (gen_random_uuid(), $1::text, $2)",
			"Not a zone"},
	} {
		t.Run("AC-66/"+c.name, func(t *testing.T) {
			tx, err := admin.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, c.stmt, o.ID, c.zone); !testdb.Violated(err, "23514", "orgs_time_zone_check") {
				t.Errorf("%s = %v, want orgs_time_zone_check", c.stmt, err)
			}
		})
	}
	t.Run("AC-66/the schema owner may move it to another IANA zone", func(t *testing.T) {
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "UPDATE orgs SET time_zone = 'Asia/Tokyo' WHERE id = $1", o.ID); err != nil {
			t.Errorf("UPDATE = %v", err)
		}
	})
}
