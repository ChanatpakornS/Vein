// Package pdpa answers a person's rights over their data under Thailand's
// Personal Data Protection Act (AC-61): Export gathers everything Vein holds
// about them; Erase deletes what is theirs alone and anonymises their row,
// keeping the names the audit log copied in; and AnonymiseLapsed erases the
// staff deactivated a year ago. The audit log itself is kept for the life
// of the contract and never changed (migration 0008).
package pdpa

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// ErasedName is the name an erased person's row keeps; the app shows its
// own word for it.
const ErasedName = "(erased)"

// Lapse is how long after their deactivation Vein anonymises a person.
const Lapse = "1 year"

// ErrStillActive reports a person who is active: they are deactivated
// first, which settles their trades (AC-54), and then erased.
var ErrStillActive = errors.New("an active person's data is not erased; deactivate them first")

// vein is Vein itself, as the actor of the anonymiser's erasures.
var vein = audit.Actor{Kind: audit.ActorSystem, Name: "Vein"}

// Data is everything Vein holds about a person, as Export gathers it. Times
// are UTC; the app shows them in the organisation's time zone.
type Data struct {
	ExportedAt time.Time    `json:"exportedAt"`
	Person     PersonData   `json:"person"`
	Units      []UnitData   `json:"units"`
	Roles      []RoleData   `json:"roles"`
	LINE       *LINEData    `json:"line,omitempty"`
	Digest     *DigestData  `json:"digest,omitempty"`
	Shifts     []ShiftData  `json:"shifts"`
	Listings   []TradeData  `json:"listings"`
	Requests   []TradeData  `json:"requests"`
	Notices    []NoticeData `json:"notices"`
	Actions    []ActionData `json:"actions"`
}

// PersonData is the person's own row.
type PersonData struct {
	ID            string     `json:"id"`
	StaffID       string     `json:"staffId"`
	Name          string     `json:"name"`
	Track         string     `json:"track"`
	Rank          string     `json:"rank"`
	Active        bool       `json:"active"`
	CreatedAt     time.Time  `json:"createdAt"`
	DeactivatedAt *time.Time `json:"deactivatedAt,omitempty"`
	ErasedAt      *time.Time `json:"erasedAt,omitempty"`
	HasPassword   bool       `json:"hasPassword"`
}

// UnitData is a unit the person is a member of.
type UnitData struct {
	Name string `json:"name"`
	Home bool   `json:"home"`
}

// RoleData is a role the person holds at a unit.
type RoleData struct {
	Role       string    `json:"role"`
	Unit       string    `json:"unit"`
	AssignedAt time.Time `json:"assignedAt"`
}

// LINEData is the person's LINE link (AC-09).
type LINEData struct {
	UserID      string    `json:"userId"`
	ConsentedAt time.Time `json:"consentedAt"`
	LinkedAt    time.Time `json:"linkedAt"`
}

// DigestData is the person's digest subscription (AC-49).
type DigestData struct {
	SendAt    string    `json:"sendAt"`
	OptedInAt time.Time `json:"optedInAt"`
}

// ShiftData is a shift the person holds or the roster gave them.
type ShiftData struct {
	Date     string    `json:"date"`
	Unit     string    `json:"unit"`
	Code     string    `json:"code"`
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
	Holds    bool      `json:"holds"`
	Rostered bool      `json:"rostered"`
}

// TradeData is a listing the person made or a request they sent, with the
// shift's date and unit.
type TradeData struct {
	Date      string    `json:"date"`
	Unit      string    `json:"unit"`
	Kind      string    `json:"kind,omitempty"`
	State     string    `json:"state"`
	Reason    string    `json:"reason,omitempty"`
	OnTop     *int      `json:"onTop,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// NoticeData is a notice the person got.
type NoticeData struct {
	Kind      string     `json:"kind"`
	CreatedAt time.Time  `json:"createdAt"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
	PushState string     `json:"pushState"`
}

// ActionData is an audit event the person made.
type ActionData struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	Target string    `json:"target"`
}

// Export returns everything Vein holds about person personID of the
// organisation tx is scoped to, at now (AC-61): their row, units, roles,
// LINE link, digest, shifts, listings, requests, notices and the audit
// events they made. Secrets are not data about the person and are left
// out: a password's hash, codes and sessions; whether they have a password
// is said. A person who is not the organisation's, or an ID that is not a
// UUID, returns an error wrapping db.ErrNotFound.
func Export(ctx context.Context, tx pgx.Tx, personID string, now time.Time) (Data, error) {
	if err := db.CheckID(personID); err != nil {
		return Data{}, fmt.Errorf("export person data: %w", err)
	}
	d := Data{ExportedAt: now.UTC()}
	p := &d.Person
	err := tx.QueryRow(ctx, `
		SELECT p.id::text, p.staff_id, p.name, t.name, r.name, p.active, p.created_at, p.deactivated_at, p.erased_at,
		       EXISTS (SELECT 1 FROM credentials c WHERE c.org_id = p.org_id AND c.person_id = p.id AND c.password_hash IS NOT NULL)
		FROM persons p
		JOIN tracks t ON t.org_id = p.org_id AND t.id = p.track_id
		JOIN ranks r ON r.org_id = p.org_id AND r.id = p.rank_id
		WHERE p.id = $1`, personID).
		Scan(&p.ID, &p.StaffID, &p.Name, &p.Track, &p.Rank, &p.Active, &p.CreatedAt, &p.DeactivatedAt, &p.ErasedAt, &p.HasPassword)
	if errors.Is(err, pgx.ErrNoRows) {
		return Data{}, fmt.Errorf("export person data: person: %w", db.ErrNotFound)
	}
	if err != nil {
		return Data{}, fmt.Errorf("export person data: %w", err)
	}
	if d.Units, err = collect(ctx, tx, `
		SELECT u.name, m.is_home FROM memberships m JOIN units u ON u.org_id = m.org_id AND u.id = m.unit_id
		WHERE m.person_id = $1 ORDER BY m.is_home DESC, u.name`, personID,
		func(r pgx.CollectableRow, u *UnitData) error { return r.Scan(&u.Name, &u.Home) }); err != nil {
		return Data{}, err
	}
	if d.Roles, err = collect(ctx, tx, `
		SELECT coalesce(ro.name, a.builtin_role), u.name, a.created_at FROM role_assignments a
		JOIN units u ON u.org_id = a.org_id AND u.id = a.unit_id
		LEFT JOIN roles ro ON ro.org_id = a.org_id AND ro.id = a.role_id
		WHERE a.person_id = $1 ORDER BY a.created_at, a.id`, personID,
		func(r pgx.CollectableRow, x *RoleData) error { return r.Scan(&x.Role, &x.Unit, &x.AssignedAt) }); err != nil {
		return Data{}, err
	}
	links, err := collect(ctx, tx, "SELECT line_user_id, consented_at, linked_at FROM line_links WHERE person_id = $1", personID,
		func(r pgx.CollectableRow, x *LINEData) error { return r.Scan(&x.UserID, &x.ConsentedAt, &x.LinkedAt) })
	if err != nil {
		return Data{}, err
	}
	if len(links) > 0 {
		d.LINE = &links[0]
	}
	digests, err := collect(ctx, tx, "SELECT to_char(send_at, 'HH24:MI'), opted_in_at FROM digest_subscriptions WHERE person_id = $1",
		personID, func(r pgx.CollectableRow, x *DigestData) error { return r.Scan(&x.SendAt, &x.OptedInAt) })
	if err != nil {
		return Data{}, err
	}
	if len(digests) > 0 {
		d.Digest = &digests[0]
	}
	if d.Shifts, err = collect(ctx, tx, `
		SELECT s.shift_date::text, u.name, st.code, s.starts_at, s.ends_at,
		       coalesce(s.holder_id = $1, false), coalesce(s.rostered_holder_id = $1, false)
		FROM shifts s JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		JOIN shift_types st ON st.org_id = s.org_id AND st.id = s.shift_type_id
		WHERE s.holder_id = $1 OR s.rostered_holder_id = $1 ORDER BY s.starts_at, s.id`, personID,
		func(r pgx.CollectableRow, x *ShiftData) error {
			return r.Scan(&x.Date, &x.Unit, &x.Code, &x.StartsAt, &x.EndsAt, &x.Holds, &x.Rostered)
		}); err != nil {
		return Data{}, err
	}
	if d.Listings, err = collect(ctx, tx, `
		SELECT s.shift_date::text, u.name, l.kind, l.state, coalesce(l.reason, ''), l.on_top, l.created_at
		FROM listings l JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		WHERE l.listed_by = $1 ORDER BY l.created_at, l.id`, personID,
		func(r pgx.CollectableRow, x *TradeData) error {
			return r.Scan(&x.Date, &x.Unit, &x.Kind, &x.State, &x.Reason, &x.OnTop, &x.CreatedAt)
		}); err != nil {
		return Data{}, err
	}
	if d.Requests, err = collect(ctx, tx, `
		SELECT s.shift_date::text, u.name, q.state, coalesce(q.reason, ''), q.created_at
		FROM trade_requests q JOIN listings l ON l.org_id = q.org_id AND l.id = q.listing_id
		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		WHERE q.requester_id = $1 ORDER BY q.created_at, q.id`, personID,
		func(r pgx.CollectableRow, x *TradeData) error {
			return r.Scan(&x.Date, &x.Unit, &x.State, &x.Reason, &x.CreatedAt)
		}); err != nil {
		return Data{}, err
	}
	if d.Notices, err = collect(ctx, tx, `
		SELECT kind, created_at, read_at, push_state FROM notifications WHERE person_id = $1 ORDER BY created_at, id`, personID,
		func(r pgx.CollectableRow, x *NoticeData) error {
			return r.Scan(&x.Kind, &x.CreatedAt, &x.ReadAt, &x.PushState)
		}); err != nil {
		return Data{}, err
	}
	if d.Actions, err = collect(ctx, tx, `
		SELECT occurred_at, action, target_label FROM audit_events WHERE actor_person_id = $1 ORDER BY occurred_at, id`, personID,
		func(r pgx.CollectableRow, x *ActionData) error { return r.Scan(&x.At, &x.Action, &x.Target) }); err != nil {
		return Data{}, err
	}
	return d, nil
}

// collect runs query with personID and scans each row into a T with scan;
// an empty result is an empty slice, so the export lists it as [].
func collect[T any](ctx context.Context, tx pgx.Tx, query, personID string, scan func(pgx.CollectableRow, *T) error) ([]T, error) {
	rows, err := tx.Query(ctx, query, personID)
	if err != nil {
		return nil, fmt.Errorf("export person data: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (T, error) {
		var x T
		err := scan(r, &x)
		return x, err
	})
	if err != nil {
		return nil, fmt.Errorf("export person data: %w", err)
	}
	if out == nil {
		out = []T{}
	}
	return out, nil
}

// Erase erases person personID's data on behalf of actor (AC-61), and
// reports whether it did: a person erased before is left as they are. It
// deletes their password and codes, sessions, LINE link and link requests,
// digest subscription, role assignments and notices; clears the reasons
// they wrote on their listings; and anonymises their row, whose name
// becomes ErasedName and whose staff ID becomes erased- and their ID's hex,
// so the rosters, trades and decisions that name them keep their shape. The
// names the audit log copied in stay, as AC-61 allows, and a person.erased
// event records the erasure. An active person returns ErrStillActive; one
// who is not the organisation's, an error wrapping db.ErrNotFound. Their row
// is locked until tx ends.
func Erase(ctx context.Context, tx pgx.Tx, actor audit.Actor, personID string) (bool, error) {
	if err := db.CheckID(personID); err != nil {
		return false, fmt.Errorf("erase person data: %w", err)
	}
	var name, home string
	var active, erased bool
	err := tx.QueryRow(ctx, `
		SELECT p.name, p.active, p.erased_at IS NOT NULL,
		       coalesce((SELECT m.unit_id::text FROM memberships m WHERE m.org_id = p.org_id AND m.person_id = p.id AND m.is_home), '')
		FROM persons p WHERE p.id = $1 FOR NO KEY UPDATE`, personID).Scan(&name, &active, &erased, &home)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("erase person data: person: %w", db.ErrNotFound)
	}
	if err != nil {
		return false, fmt.Errorf("erase person data: %w", err)
	}
	if erased {
		return false, nil
	}
	if active {
		return false, ErrStillActive
	}
	for _, q := range []string{
		"DELETE FROM credentials WHERE person_id = $1",
		"DELETE FROM sessions WHERE person_id = $1",
		"DELETE FROM line_link_requests WHERE person_id = $1",
		"DELETE FROM line_links WHERE person_id = $1",
		"DELETE FROM digest_subscriptions WHERE person_id = $1",
		"DELETE FROM role_assignments WHERE person_id = $1",
		"DELETE FROM notifications WHERE person_id = $1",
		"UPDATE listings SET reason = NULL WHERE listed_by = $1 AND reason IS NOT NULL",
		`UPDATE persons SET name = '` + ErasedName + `', staff_id = 'erased-' || replace(id::text, '-', ''), erased_at = now()
		 WHERE id = $1`,
	} {
		if _, err := tx.Exec(ctx, q, personID); err != nil {
			return false, fmt.Errorf("erase person data: %w", err)
		}
	}
	if err := audit.Record(ctx, tx, actor, audit.Event{Action: "person.erased", TargetType: "person", TargetID: personID,
		TargetLabel: name, ScopeUnitID: home}); err != nil {
		return false, err
	}
	return true, nil
}

// AnonymiseLapsed erases, as Vein, the data of each person of the
// organisation tx is scoped to who was deactivated a Lapse or more before
// now and is not yet erased (AC-61), skipping one another transaction
// holds, and returns how many it erased.
func AnonymiseLapsed(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text FROM persons
		WHERE NOT active AND erased_at IS NULL AND deactivated_at <= $1::timestamptz - $2::interval
		ORDER BY deactivated_at, id
		FOR NO KEY UPDATE SKIP LOCKED`, now, Lapse)
	if err != nil {
		return 0, fmt.Errorf("anonymise lapsed people: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("anonymise lapsed people: %w", err)
	}
	n := 0
	for _, id := range ids {
		erased, err := Erase(ctx, tx, vein, id)
		if err != nil {
			return n, fmt.Errorf("anonymise lapsed people: %w", err)
		}
		if erased {
			n++
		}
	}
	return n, nil
}

// LapsedOrgs returns the organisations with someone to anonymise at now,
// through orgs_with_lapsed_people (migration 0022), which row-level security
// does not hide them from.
func LapsedOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	var ids []string
	if err := pool.QueryRow(ctx, "SELECT public.orgs_with_lapsed_people($1::timestamptz - $2::interval)::text[]", now, Lapse).
		Scan(&ids); err != nil {
		return nil, fmt.Errorf("organisations with people to anonymise: %w", err)
	}
	return ids, nil
}
