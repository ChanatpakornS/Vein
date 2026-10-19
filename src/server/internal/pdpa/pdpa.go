// Package pdpa answers a person's rights over their data under Thailand's
// Personal Data Protection Act (AC-61): Export gathers everything Vein holds
// about them; Erase deletes what is theirs alone and anonymises their row,
// keeping the names the audit log copied in; and AnonymiseLapsed erases the
// staff deactivated a year ago. The same hourly round deletes the sessions
// and LINE link requests that expired more than a day ago
// (ClearExpiredSignIns, AC-67). The audit log itself is kept for the life
// of the contract and never changed (migration 0008), but for the
// free-text reasons an erased person wrote, which read ErasedReason
// (migration 0025, AC-65).
package pdpa

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// ErasedName is the name an erased person's row keeps; the app shows its
// own word for it.
const ErasedName = "(erased)"

// ErasedReason replaces every free-text reason an erased person wrote
// (AC-65): on their listings, on the requests they rejected, in their
// trade decisions, where a reassignment or an override must keep one
// (trade_decisions_reason_required), and in the audit events they made.
const ErasedReason = "(erased)"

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
	ExportedAt time.Time      `json:"exportedAt"`
	Person     PersonData     `json:"person"`
	Units      []UnitData     `json:"units"`
	Roles      []RoleData     `json:"roles"`
	LINE       *LINEData      `json:"line,omitempty"`
	Digest     *DigestData    `json:"digest,omitempty"`
	Shifts     []ShiftData    `json:"shifts"`
	Listings   []TradeData    `json:"listings"`
	Requests   []TradeData    `json:"requests"`
	Decisions  []DecisionData `json:"decisions"`
	Notices    []NoticeData   `json:"notices"`
	Actions    []ActionData   `json:"actions"`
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

// DecisionData is a trade decision the person took as an approver, or
// gave or took a shift in, with the shift's date and unit. Reason is the
// decider's.
type DecisionData struct {
	Date      string    `json:"date"`
	Unit      string    `json:"unit"`
	Outcome   string    `json:"outcome"`
	AsDecider bool      `json:"asDecider"`
	AsHolder  bool      `json:"asHolder"`
	AsTaker   bool      `json:"asTaker"`
	Reason    string    `json:"reason,omitempty"`
	Override  bool      `json:"override"`
	DecidedAt time.Time `json:"decidedAt"`
}

// NoticeData is a notice the person got.
type NoticeData struct {
	Kind      string     `json:"kind"`
	CreatedAt time.Time  `json:"createdAt"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
	PushState string     `json:"pushState"`
}

// ActionData is an audit event the person made (Made), or one about them:
// whose target is their person row, such as a role given them, their
// deactivation or their erasure. Who made an event about them is left out,
// as that is another person's data.
type ActionData struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Made   bool      `json:"made"`
}

// Export returns everything Vein holds about person personID of the
// organisation tx is scoped to, at now (AC-61): their row, units, roles,
// LINE link, digest, shifts, listings, requests, the trade decisions they
// took, gave or took a shift in, notices, and the audit events they made or
// that are about them (ActionData). Secrets are not data about the person and are left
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
	if d.Decisions, err = collect(ctx, tx, `
		SELECT s.shift_date::text, u.name, d.outcome, d.decided_by = $1, coalesce(d.holder_id = $1, false), d.taker_id = $1,
		       coalesce(d.reason, ''), d.override, d.decided_at
		FROM trade_decisions d JOIN shifts s ON s.org_id = d.org_id AND s.id = d.shift_id
		JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		WHERE d.decided_by = $1 OR d.holder_id = $1 OR d.taker_id = $1 ORDER BY d.decided_at, d.id`, personID,
		func(r pgx.CollectableRow, x *DecisionData) error {
			return r.Scan(&x.Date, &x.Unit, &x.Outcome, &x.AsDecider, &x.AsHolder, &x.AsTaker, &x.Reason, &x.Override, &x.DecidedAt)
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
		SELECT occurred_at, action, target_label, coalesce(actor_person_id = $1, false) FROM audit_events
		WHERE actor_person_id = $1 OR (target_type = 'person' AND target_id = $1) ORDER BY occurred_at, id`, personID,
		func(r pgx.CollectableRow, x *ActionData) error { return r.Scan(&x.At, &x.Action, &x.Target, &x.Made) }); err != nil {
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
// digest subscription, role assignments and notices; replaces every
// free-text reason they wrote with ErasedReason (AC-65): their listings',
// the decline reasons of the requests they rejected, their trade
// decisions', and those in the audit events they made (erase_audit_reasons,
// migration 0025); and anonymises their row, whose name
// becomes ErasedName and whose staff ID becomes erased- and their ID's hex,
// so the rosters, trades and decisions that name them keep their shape. The
// names the audit log copied in stay, as AC-61 allows, as do its events,
// their kinds and times, and a person.erased event records the erasure. An
// active person returns ErrStillActive; one
// who is not the organisation's, an error wrapping db.ErrNotFound. Their row
// and the organisation (org.LockOrg) are locked until tx ends.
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
	// Lock order (trade/state.go): the person's row, FOR NO KEY UPDATE, as a
	// deactivation takes it, then the organisation, then the UPDATE of the
	// row, which locks it as FOR UPDATE does, as it changes the staff ID. That
	// UPDATE comes before the deletes: it waits out a trade action in flight
	// that key-share locks the row to tell them something, so the deletes see
	// what it committed; and the organisation's lock keeps Approve, Reassign
	// and the sweeps out until tx ends.
	if err := org.LockOrg(ctx, tx); err != nil {
		return false, fmt.Errorf("erase person data: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE persons SET name = $2, staff_id = 'erased-' || replace(id::text, '-', ''), erased_at = now()
		WHERE id = $1`, personID, ErasedName); err != nil {
		return false, fmt.Errorf("erase person data: %w", err)
	}
	for _, q := range []string{
		"DELETE FROM credentials WHERE person_id = $1",
		"DELETE FROM sessions WHERE person_id = $1",
		"DELETE FROM line_link_requests WHERE person_id = $1",
		"DELETE FROM line_links WHERE person_id = $1",
		"DELETE FROM digest_subscriptions WHERE person_id = $1",
		"DELETE FROM role_assignments WHERE person_id = $1",
		"DELETE FROM notifications WHERE person_id = $1",
	} {
		if _, err := tx.Exec(ctx, q, personID); err != nil {
			return false, fmt.Errorf("erase person data: %w", err)
		}
	}
	// Every free-text reason they wrote reads ErasedReason (AC-65). A
	// request's reason is free text only when an approver rejected it; a
	// declined one's is a code Vein wrote.
	for _, q := range []string{
		"UPDATE listings SET reason = $2 WHERE listed_by = $1 AND reason IS NOT NULL",
		`UPDATE trade_requests q SET reason = $2
		 WHERE q.state = 'rejected' AND q.reason IS NOT NULL AND EXISTS (
		     SELECT 1 FROM trade_decisions d
		     WHERE d.org_id = q.org_id AND d.request_id = q.id AND d.outcome = 'rejected' AND d.decided_by = $1)`,
		"UPDATE trade_decisions SET reason = $2 WHERE decided_by = $1 AND reason IS NOT NULL",
	} {
		if _, err := tx.Exec(ctx, q, personID, ErasedReason); err != nil {
			return false, fmt.Errorf("erase person data: %w", err)
		}
	}
	// The server may not update the audit log; erase_audit_reasons makes
	// this one change, to a person erased above (migration 0025).
	if _, err := tx.Exec(ctx, "SELECT erase_audit_reasons($1)", personID); err != nil {
		return false, fmt.Errorf("erase person data: audit reasons: %w", err)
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
// holds, and returns how many it erased. Each erasure runs in a savepoint:
// one that fails is rolled back alone, and the others go on, so one person
// does not hold up the organisation's run. The error joins each failure's,
// naming the person; the caller commits what was erased all the same.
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
	var failed error
	for _, id := range ids {
		var erased bool
		err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
			var err error
			erased, err = Erase(ctx, sp, vein, id)
			return err
		})
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("anonymise lapsed person %s: %w", id, err))
			if ctx.Err() != nil {
				return n, failed
			}
			continue
		}
		if erased {
			n++
		}
	}
	return n, failed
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
