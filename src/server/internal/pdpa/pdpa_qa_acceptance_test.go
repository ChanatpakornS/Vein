package pdpa_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// snapshot returns, by table, a text fingerprint of the rows of person p in
// the fixture's organisation that an erasure of someone else must not
// touch, and of the whole audit log.
func (f fixture) snapshot(t *testing.T, p people.Person) map[string]string {
	t.Helper()
	out := map[string]string{}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		for table, q := range map[string]string{
			"person":    "SELECT coalesce(string_agg(to_jsonb(x)::text, ','), '') FROM (SELECT * FROM persons WHERE id = $1) x",
			"roles":     "SELECT coalesce(string_agg(to_jsonb(x)::text, ',' ORDER BY x.id), '') FROM role_assignments x WHERE person_id = $1",
			"creds":     "SELECT coalesce(string_agg(to_jsonb(x)::text, ','), '') FROM credentials x WHERE person_id = $1",
			"line":      "SELECT coalesce(string_agg(to_jsonb(x)::text, ','), '') FROM line_links x WHERE person_id = $1",
			"digest":    "SELECT coalesce(string_agg(to_jsonb(x)::text, ','), '') FROM digest_subscriptions x WHERE person_id = $1",
			"notices":   "SELECT coalesce(string_agg(to_jsonb(x)::text, ',' ORDER BY x.id), '') FROM notifications x WHERE person_id = $1",
			"listings":  "SELECT coalesce(string_agg(to_jsonb(x)::text, ',' ORDER BY x.id), '') FROM listings x WHERE listed_by = $1",
			"audit log": "SELECT coalesce(string_agg(to_jsonb(x)::text, ',' ORDER BY x.id), '') FROM audit_events x WHERE $1::uuid IS NOT NULL",
		} {
			var v string
			if err := tx.QueryRow(context.Background(), q, p.ID).Scan(&v); err != nil {
				return err
			}
			out[table] = v
		}
		return nil
	})
	return out
}

// AC-61: an erasure takes only the erased person's data: the others of the
// organisation and of another organisation keep theirs, and the audit log
// keeps every event it held, unchanged, adding only person.erased.
func TestAC61ErasureTakesOnlyThePersonsData(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	other := newFixture(t, pool)
	// Ben, still active, gets data of his own beside Ann's; the other
	// organisation's Ann is deactivated too, so only the scoping spares her.
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO listings (shift_id, kind, listed_by, reason, state, closed_at) VALUES ($1, 'release', $2, 'Ben''s reason', 'cancelled', now())",
			f.shift, f.ben.ID)
		return err
	})
	other.deactivate(t, other.ann)
	f.deactivate(t, f.ann)
	benBefore, otherBefore, auditBefore := f.snapshot(t, f.ben), other.snapshot(t, other.ann), f.snapshot(t, f.ann)["audit log"]

	t.Run("AC-61/another organisation's person is not found", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), other.ann.ID); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("err = %v, want not found", err)
			}
			return nil
		})
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), f.ann.ID)
		return err
	})
	t.Run("AC-61/the others of the organisation keep their data", func(t *testing.T) {
		after := f.snapshot(t, f.ben)
		for table, v := range benBefore {
			if table != "audit log" && after[table] != v {
				t.Errorf("Ben's %s changed:\n before %s\n after  %s", table, v, after[table])
			}
		}
	})
	t.Run("AC-61/another organisation's person keeps all their data", func(t *testing.T) {
		after := other.snapshot(t, other.ann)
		for table, v := range otherBefore {
			if after[table] != v {
				t.Errorf("the other Ann's %s changed:\n before %s\n after  %s", table, v, after[table])
			}
		}
	})
	t.Run("AC-61/the audit log keeps every event unchanged and adds person.erased", func(t *testing.T) {
		var kept, added int
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `
				SELECT count(*) FILTER (WHERE strpos($1, to_jsonb(x)::text) > 0),
				       count(*) FILTER (WHERE strpos($1, to_jsonb(x)::text) = 0 AND action = 'person.erased' AND target_label = 'Ann')
				FROM audit_events x`, auditBefore).Scan(&kept, &added)
		})
		var total int
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM audit_events").Scan(&total)
		})
		if added != 1 || kept+added != total || kept == 0 {
			t.Errorf("events kept unchanged %d, person.erased added %d, total %d", kept, added, total)
		}
	})
}

// AC-61: the anonymiser erases only the lapsed people of the organisation
// it runs in, and a person reactivated and deactivated again counts from
// the later deactivation.
func TestAC61AnonymisingStaysInItsOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	other := newFixture(t, pool)
	f.deactivate(t, f.ann)
	other.deactivate(t, other.ann)
	yearOn := time.Now().AddDate(1, 0, 1)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		n, err := pdpa.AnonymiseLapsed(ctx, tx, yearOn)
		if n != 1 {
			t.Errorf("anonymised %d, want 1", n)
		}
		return err
	})
	t.Run("AC-61/another organisation's lapsed person is left for its own run", func(t *testing.T) {
		var p people.Person
		testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
			var err error
			p, err = people.Get(ctx, tx, other.ann.ID)
			return err
		})
		if p.Erased || p.Name != "Ann" {
			t.Errorf("the other Ann = %+v", p)
		}
		orgs, err := pdpa.LapsedOrgs(ctx, pool, yearOn)
		if err != nil {
			t.Fatal(err)
		}
		listed := map[string]bool{}
		for _, id := range orgs {
			listed[id] = true
		}
		if listed[f.org.ID] || !listed[other.org.ID] {
			t.Errorf("LapsedOrgs lists f %v, other %v; want only other", listed[f.org.ID], listed[other.org.ID])
		}
	})
	t.Run("AC-61/an active person is never anonymised", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			n, err := pdpa.AnonymiseLapsed(ctx, tx, time.Now().AddDate(50, 0, 0))
			if n != 0 {
				t.Errorf("anonymised %d, want 0 (Ben is active)", n)
			}
			return err
		})
	})
	t.Run("AC-61/reactivated and deactivated again, a person counts from the later date", func(t *testing.T) {
		testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
			// The first deactivation dated two years back, then a return and a new one.
			if _, err := tx.Exec(ctx, "UPDATE persons SET deactivated_at = now() - interval '2 years' WHERE id = $1", other.ann.ID); err != nil {
				return err
			}
			if _, err := people.SetActive(ctx, tx, other.ann.ID, true); err != nil {
				return err
			}
			if _, err := people.SetActive(ctx, tx, other.ann.ID, false); err != nil {
				return err
			}
			n, err := pdpa.AnonymiseLapsed(ctx, tx, time.Now().AddDate(0, 11, 0))
			if n != 0 {
				t.Errorf("anonymised %d eleven months after the later deactivation, want 0", n)
			}
			return err
		})
	})
}

// AC-61: the export lists the trade requests a person sent.
func TestAC61TheExportListsTheRequestsSent(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	var d pdpa.Data
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO trade_requests (listing_id, requester_id)
			SELECT id, $2 FROM listings WHERE shift_id = $1`, f.shift, f.ben.ID); err != nil {
			return err
		}
		var err error
		d, err = pdpa.Export(ctx, tx, f.ben.ID, time.Now())
		return err
	})
	if len(d.Requests) != 1 || d.Requests[0].Date != "2026-11-12" || d.Requests[0].State != "active" || d.Requests[0].Unit != "Ward 5A" {
		t.Errorf("requests = %+v", d.Requests)
	}
	if len(d.Listings) != 0 || d.LINE != nil || d.Digest != nil {
		t.Errorf("Ben's export holds Ann's data: listings %+v, LINE %+v, digest %+v", d.Listings, d.LINE, d.Digest)
	}
}
