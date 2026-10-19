package loadtest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// The hospital AC-59 sizes Vein for (AC-75): 5,000 staff in 200 units.
const (
	staffCount  = 5000
	unitCount   = 200
	departments = 9  // under the root, each a trading boundary
	surgeryWard = 50 // the 50-person unit Open for me is timed in (AC-59)
	// surgeryWards is how many wards Surgery, the department of the
	// 50-person ward, has: the ward and four of about 26 people, whose
	// open shifts the ward's members see too.
	surgeryWards = 5
	// shiftsEach is how many shifts each person works in a month: every day
	// but every third, as TestAC59OpenForMeForAMonthTakesUnderASecond
	// rosters them.
	shiftsEach = 20
	// releaseEvery: every tenth shift of every roster is released, the busy
	// month of the AC-59 test, across the whole organisation.
	releaseEvery = 10
	// surgeryPending is how many of the 50-person ward's listings wait for
	// its approver, more than two pages; pendingEvery picks every fifth
	// listing of the other wards for theirs.
	surgeryPending = 120
	pendingEvery   = 5
	// historyMonths is how many months of past rosters the hospital has
	// kept, each a copy of the first month's, with every tenth shift's
	// listing closed: a read that grows with what is kept is timed
	// against them.
	historyMonths = 6
)

// months are the two published months: Open for me's month and the rest of
// the dashboard's six weeks.
var months = []roster.Month{{Year: 2026, Month: time.November}, {Year: 2026, Month: time.December}}

// now is when the load test's requests are made: the morning of the day
// before the first month, in Bangkok.
var now = time.Date(2026, time.October, 31, 2, 0, 0, 0, time.UTC)

// hospital is the seeded organisation, with the people the load test
// signs in as.
type hospital struct {
	org org.Org
	// member is an RN of the 50-person ward, who trades.
	member people.Person
	// approver approves at the 50-person ward and is a party to none of
	// its pending trades.
	approver people.Person
	// admin is the Org Admin, at the root, who manages everyone.
	admin people.Person
	// ward is the 50-person ward.
	ward string
}

// ward is one ward and its members, the first of whom approves there.
type ward struct {
	id      string
	members []people.Person
}

// seed builds the hospital in the organisation it creates on pool. It
// uses Vein's own stores for everything they check (units, people, roles,
// rosters), and SQL for the listings and picks, as
// TestAC59OpenForMeForAMonthTakesUnderASecond does.
func seed(t *testing.T, pool *db.AppPool) hospital {
	t.Helper()
	ctx := context.Background()
	start := time.Now()
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Load Hospital", Slug: "load"})
	if err != nil {
		t.Fatal(err)
	}
	h := hospital{org: o}
	in := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := db.InOrg(ctx, pool, o.ID, fn); err != nil {
			t.Fatal(err)
		}
	}

	// Units: the root, nine departments, each a trading boundary, and 190
	// wards: Surgery has five, the 50-person ward first; the others share
	// the rest.
	var depts []string
	var wardIDs [][]string
	in(func(tx pgx.Tx) error {
		wardsLeft := unitCount - 1 - departments - surgeryWards
		for d := range departments {
			u, err := org.AddUnit(ctx, tx, o.RootUnitID, fmt.Sprintf("Department %d", d+1))
			if err != nil {
				return err
			}
			if err := org.SetBoundary(ctx, tx, u.ID, true); err != nil {
				return err
			}
			depts = append(depts, u.ID)
			n := surgeryWards
			if d > 0 {
				n = wardsLeft / (departments - 1)
				if d <= wardsLeft%(departments-1) {
					n++
				}
			}
			var ids []string
			for w := range n {
				u, err := org.AddUnit(ctx, tx, depts[d], fmt.Sprintf("Ward %d-%d", d+1, w+1))
				if err != nil {
					return err
				}
				ids = append(ids, u.ID)
			}
			wardIDs = append(wardIDs, ids)
		}
		return nil
	})
	h.ward = wardIDs[0][0]

	// One track, three shift types of eight hours.
	var nursing track.Track
	var types []shifttype.Type
	in(func(tx pgx.Tx) error {
		var err error
		if nursing, err = track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"}); err != nil {
			return err
		}
		for _, f := range []shifttype.Fields{
			{Code: "M", Label: "Morning", Start: 7 * 60, Length: 8 * 60, Colour: "#2563eb"},
			{Code: "A", Label: "Afternoon", Start: 15 * 60, Length: 8 * 60, Colour: "#16a34a"},
			{Code: "N", Label: "Night", Start: 23 * 60, Length: 8 * 60, Colour: "#7c3aed"},
		} {
			f.TrackID = nursing.ID
			st, err := shifttype.Create(ctx, tx, f)
			if err != nil {
				return err
			}
			types = append(types, st)
		}
		return nil
	})

	// People: the Org Admin at the root, 50 in the first ward, the rest
	// shared by the other wards; each ward's first person is a Senior RN.
	var wards []ward
	var list []people.NewPerson
	var allWards []string
	for _, ids := range wardIDs {
		allWards = append(allWards, ids...)
	}
	list = append(list, people.NewPerson{StaffID: "S00000", Name: "Admin Somchai", TrackID: nursing.ID,
		RankID: nursing.Ranks[1].ID, HomeUnitID: o.RootUnitID})
	rest := staffCount - 1 - surgeryWard
	for i, id := range allWards {
		n := surgeryWard
		if i > 0 {
			n = rest / (len(allWards) - 1)
			if i <= rest%(len(allWards)-1) {
				n++
			}
		}
		for j := range n {
			rank := nursing.Ranks[0].ID
			if j == 0 {
				rank = nursing.Ranks[1].ID
			}
			list = append(list, people.NewPerson{StaffID: fmt.Sprintf("S%05d", len(list)), Name: fmt.Sprintf("Nurse %d-%d", i+1, j+1),
				TrackID: nursing.ID, RankID: rank, HomeUnitID: id})
		}
	}
	if len(list) != staffCount {
		t.Fatalf("seeded %d people, want %d", len(list), staffCount)
	}
	in(func(tx pgx.Tx) error {
		im, err := people.PlanImport(ctx, tx, list)
		if err != nil {
			return err
		}
		ids, err := people.ApplyImport(ctx, tx, im)
		if err != nil {
			return err
		}
		byWard := map[string]int{} // a ward's index in wards
		for i, p := range list {
			person := people.Person{ID: ids[i], StaffID: p.StaffID, Name: p.Name, TrackID: p.TrackID, RankID: p.RankID,
				Active: true, HomeUnitID: p.HomeUnitID}
			if i == 0 {
				h.admin = person
				continue
			}
			w, ok := byWard[p.HomeUnitID]
			if !ok {
				w = len(wards)
				wards = append(wards, ward{id: p.HomeUnitID})
				byWard[p.HomeUnitID] = w
			}
			wards[w].members = append(wards[w].members, person)
		}
		return nil
	})
	h.approver, h.member = wards[0].members[0], wards[0].members[1]

	// Roles: everyone trades at their ward, each ward's first person
	// approves there, each department's first ward's head approves at the
	// department too, and the admin is the Org Admin.
	in(func(tx pgx.Tx) error {
		if _, err := rbac.Assign(ctx, tx, h.admin.ID, o.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		var persons, units, roles []string
		for _, w := range wards {
			for i, p := range w.members {
				persons, units, roles = append(persons, p.ID), append(units, w.id), append(roles, string(rbac.Staff))
				if i == 0 {
					persons, units, roles = append(persons, p.ID), append(units, w.id), append(roles, string(rbac.Approver))
				}
			}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO role_assignments (person_id, unit_id, builtin_role)
			SELECT * FROM unnest($1::uuid[], $2::uuid[], $3::text[])`, persons, units, roles)
		return err
	})

	// Rosters: both months of every ward, published, each person working
	// shiftsEach shifts a month in turn.
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	var tree *org.Tree
	in(func(tx pgx.Tx) error {
		tree, err = org.LoadTree(ctx, tx)
		return err
	})
	for _, w := range wards {
		in(func(tx pgx.Tx) error {
			for _, m := range months {
				r, _, err := roster.Ensure(ctx, tx, w.id, m)
				if err != nil {
					return err
				}
				var shifts []roster.NewShift
				for i, p := range w.members {
					worked := 0
					for day := 1; day <= m.Days() && worked < shiftsEach; day++ {
						if (day+i)%3 == 0 {
							continue
						}
						s, err := roster.Build(roster.Place{Tree: tree, UnitID: w.id, Month: m, Loc: loc}, m.Date(day), types[(day+i)%3], p, "")
						if err != nil {
							return err
						}
						shifts = append(shifts, s)
						worked++
					}
				}
				if _, err := roster.Add(ctx, tx, r, shifts); err != nil {
					return err
				}
				if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
					return err
				}
			}
			return nil
		})
	}

	// Listings: every tenth shift of every roster, released by its holder.
	// Picks: the 50-person ward's first surgeryPending listings, and every
	// fifth listing elsewhere, picked by the ward's next person, wait for
	// an approver.
	in(func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO listings (shift_id, kind, listed_by)
			SELECT id, 'release', holder_id FROM (
			    SELECT id, holder_id, row_number() OVER (PARTITION BY roster_id ORDER BY starts_at, holder_id) AS n FROM shifts) s
			WHERE n % $1 = 1`, releaseEvery); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			WITH ranked AS (
			    SELECT l.id, s.unit_id, s.holder_id,
			           row_number() OVER (PARTITION BY s.unit_id ORDER BY s.starts_at, l.id) AS n
			    FROM listings l JOIN shifts s ON s.id = l.shift_id),
			chosen AS (
			    SELECT r.id, (SELECT m.person_id FROM memberships m JOIN persons p ON p.id = m.person_id
			                  WHERE m.unit_id = r.unit_id AND m.person_id <> r.holder_id AND m.person_id <> $3
			                  ORDER BY p.staff_id LIMIT 1 OFFSET 1) AS requester
			    FROM ranked r
			    WHERE (r.unit_id = $1 AND r.n <= $2) OR (r.unit_id <> $1 AND r.n % $4 = 0)),
			requested AS (
			    INSERT INTO trade_requests (listing_id, requester_id, state)
			    SELECT id, requester, 'picked' FROM chosen
			    RETURNING id, listing_id)
			UPDATE listings l SET state = 'pending', picked_request_id = q.id
			FROM requested q WHERE l.id = q.listing_id`, h.ward, surgeryPending, h.approver.ID, pendingEvery)
		return err
	})
	// History: historyMonths months before the first, each a copy of it,
	// published, with every tenth shift's listing expired.
	in(func(tx pgx.Tx) error {
		first := months[0].First()
		if _, err := tx.Exec(ctx, `
			WITH made AS (
			    INSERT INTO rosters (unit_id, month, status, published_at)
			    SELECT r.unit_id, (r.month - make_interval(months => k))::date, 'published', now()
			    FROM rosters r CROSS JOIN generate_series(1, $2) AS k
			    WHERE r.month = $1
			    RETURNING id, unit_id, month)
			INSERT INTO shifts (roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, holder_id,
			                    rostered_holder_id, starts_at, ends_at)
			SELECT m.id, m.unit_id, m.month, s.shift_date + (m.month - s.month), s.shift_type_id, s.track_id, s.min_rank_id,
			       s.holder_id, s.holder_id, s.starts_at + (m.month - s.month) * interval '1 day',
			       s.ends_at + (m.month - s.month) * interval '1 day'
			FROM made m
			JOIN rosters r ON r.unit_id = m.unit_id AND r.month = $1
			JOIN shifts s ON s.roster_id = r.id`, first, historyMonths); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO listings (shift_id, kind, listed_by, state, closed_at)
			SELECT id, 'release', holder_id, 'expired', starts_at FROM (
			    SELECT s.id, s.holder_id, s.starts_at,
			           row_number() OVER (PARTITION BY s.roster_id ORDER BY s.starts_at, s.holder_id) AS n
			    FROM shifts s WHERE s.month < $1) x
			WHERE n % $2 = 1`, first, releaseEvery)
		return err
	})
	// Fresh statistics, as autovacuum keeps them on a running server: a new
	// database has none, and the planner then guesses at every read timed.
	// Only the tables' owner may analyse them, not the application role.
	owner, ok := owners.Load(pool)
	if !ok {
		t.Fatal("seed: open the pool with appPool, which knows the database's owner")
	}
	if _, err := owner.(*pgxpool.Pool).Exec(ctx, "VACUUM ANALYZE"); err != nil {
		t.Fatal(err)
	}
	t.Logf("seeded %d staff in %d units, with %d months kept, in %v", staffCount, unitCount, historyMonths,
		time.Since(start).Round(time.Millisecond))
	return h
}
