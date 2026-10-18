// Package notice keeps the notices Vein gives a person: that a roster of
// one of their units was published (AC-14), what happened to a trade they
// are part of (Plan 8), that a trade waits on them before its cutoff, and
// their daily digest (AC-47, AC-49). Every notice is in the app; each kind
// LINE carries also waits, as an outbox row, for internal/notify to send it
// to the person's linked LINE account.
package notice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Kind is what a notice is about.
type Kind string

// KindRosterPublished tells a member of a unit that its roster for a month
// was published.
const KindRosterPublished Kind = "roster.published"

// The kinds of notice about a shift being traded, each naming the shift.
const (
	// KindTradeRequested tells a holder someone requested their shift.
	KindTradeRequested Kind = "trade.requested"
	// KindTradeWithdrawn tells a holder a request was withdrawn (AC-48).
	KindTradeWithdrawn Kind = "trade.withdrawn"
	// KindTradePicked tells the picked requester and the approvers that
	// the holder picked a request (AC-29).
	KindTradePicked Kind = "trade.picked"
	// KindTradeApproved tells the holder and the taker a trade was
	// approved (AC-36).
	KindTradeApproved Kind = "trade.approved"
	// KindTradeRejected tells the taker and the holder an approver
	// rejected the picked request (AC-39).
	KindTradeRejected Kind = "trade.rejected"
	// KindTradeDeclined tells a requester their request was declined: the
	// shift went to someone else, or they are no longer eligible (AC-53).
	KindTradeDeclined Kind = "trade.declined"
	// KindTradeCancelled tells everyone involved a listing was cancelled
	// (AC-17, AC-30, AC-54).
	KindTradeCancelled Kind = "trade.cancelled"
	// KindTradeExpired tells everyone involved a listing reached its
	// cutoff (AC-31, AC-56).
	KindTradeExpired Kind = "trade.expired"
	// KindTradeFYI tells the approvers of a taker's home unit that they
	// took a shift of another unit; they cannot block it (AC-35).
	KindTradeFYI Kind = "trade.fyi"
	// KindShiftReassigned tells the old and new holder, and both home
	// units' approvers, of an emergency reassignment (AC-40).
	KindShiftReassigned Kind = "shift.reassigned"
	// KindShiftFlagged tells a Roster Manager that a rostered shift's
	// holder was deactivated (AC-54).
	KindShiftFlagged Kind = "shift.flagged"
	// KindTradeReminder tells the holder, or the routed approvers, that a
	// trade waiting on them reaches its cutoff in 12 hours (AC-47).
	KindTradeReminder Kind = "trade.reminder"
)

// KindDigest is a person's daily digest of the new listings and vacancies
// they can book (AC-49). It names no shift; Digest lists them.
const KindDigest Kind = "digest.daily"

// byLINE are the kinds LINE carries besides the app (AC-47). Every other
// kind stays in the app: a withdrawn request (AC-48), a Roster Manager's
// flag, which AC-47 does not list, and any kind not named here, so a new
// kind is never pushed until it is added. migration 0021's
// notifications_in_app_only refuses the in-app-only kinds it names.
var byLINE = []Kind{KindRosterPublished, KindTradeRequested, KindTradePicked, KindTradeApproved, KindTradeRejected,
	KindTradeDeclined, KindTradeCancelled, KindTradeExpired, KindTradeFYI, KindShiftReassigned, KindTradeReminder,
	KindDigest}

// ByLINE reports whether LINE carries notices of kind k, besides the app.
func (k Kind) ByLINE() bool { return slices.Contains(byLINE, k) }

// The push states of a notice on its way to LINE (migration 0021).
const (
	// PushNone is a notice for the app alone, which LINE never carries.
	PushNone = "none"
	// PushPending is a notice waiting to be pushed, from push_after on.
	PushPending = "pending"
	// PushSending is a notice claimed by a push that has not reported
	// back; it is claimed again after push_after.
	PushSending = "sending"
	// PushSent is a notice LINE took, at pushed_at.
	PushSent = "sent"
	// PushUnlinked is a notice to a person with no LINE linked (AC-10).
	PushUnlinked = "unlinked"
	// PushNoChannel is a notice of an organisation that has not connected
	// its LINE Official Account (AC-08).
	PushNoChannel = "no_channel"
	// PushFailed is a notice LINE refused for good, or whose every try
	// failed.
	PushFailed = "failed"
)

// pushState is the push_state a new notice of kind k starts in: pending
// for LINE, none for the app alone (migration 0021).
func pushState(k Kind) string {
	if k.ByLINE() {
		return PushPending
	}
	return PushNone
}

// Notice is one notice to one person.
type Notice struct {
	ID   string
	Kind Kind
	// RosterID, UnitID and Month, YYYY-MM, are the roster a roster notice
	// is about.
	RosterID string
	UnitID   string
	Month    string
	// ShiftID is the shift a notice about a trade is about; empty once the
	// shift is deleted.
	ShiftID string
	// RosterChange is, for a listing that a Roster Manager's change or
	// removal of its shift cancelled, the shift as it was then (AC-64);
	// nil for every other notice.
	RosterChange *Shift
	// Count is how many listings a digest names; 0 for other kinds.
	Count     int
	CreatedAt time.Time
	// ReadAt is when the person read the notice; zero while it is unread.
	ReadAt time.Time
}

// Shift is a shift as a notice keeps it, for when the shift has changed or
// is gone: its date, YYYY-MM-DD, its shift type's code and label, and its
// unit's name.
type Shift struct {
	Date  string `json:"date"`
	Code  string `json:"code"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
}

// MaxListed is the most notices List returns, and the most MarkRead's
// callers take at once.
const MaxListed = 50

// RosterPublished tells every active member of roster rosterID's unit,
// home or secondary, that it was published, and returns how many it told.
// A roster that is not the organisation's tells no one.
func RosterPublished(ctx context.Context, tx pgx.Tx, rosterID string) (int, error) {
	if err := db.CheckID(rosterID); err != nil {
		return 0, fmt.Errorf("notify roster published: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO notifications (person_id, kind, roster_id, push_state)
		SELECT DISTINCT p.id, $2, r.id, $3
		FROM rosters r
		JOIN memberships m ON m.org_id = r.org_id AND m.unit_id = r.unit_id
		JOIN persons p ON p.org_id = m.org_id AND p.id = m.person_id AND p.active
		WHERE r.id = $1`, rosterID, string(KindRosterPublished), pushState(KindRosterPublished))
	if err != nil {
		return 0, fmt.Errorf("notify roster published: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// About tells each active person of personIDs, once, kind about shift
// shiftID, and returns how many it told. A shift or person that is not the
// organisation's tells no one. An ID that is not a UUID returns an error
// wrapping db.ErrNotFound before the database sees it.
func About(ctx context.Context, tx pgx.Tx, kind Kind, shiftID string, personIDs []string) (int, error) {
	if err := db.CheckID(shiftID); err != nil {
		return 0, fmt.Errorf("notify %s: %w", kind, err)
	}
	for _, id := range personIDs {
		if err := db.CheckID(id); err != nil {
			return 0, fmt.Errorf("notify %s: person: %w", kind, err)
		}
	}
	if len(personIDs) == 0 {
		return 0, nil
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO notifications (person_id, kind, shift_id, push_state)
		SELECT p.id, $2, s.id, $4
		FROM persons p JOIN shifts s ON s.org_id = p.org_id AND s.id = $1
		WHERE p.id = ANY ($3::uuid[]) AND p.active`, shiftID, string(kind), personIDs, pushState(kind))
	if err != nil {
		return 0, fmt.Errorf("notify %s: %w", kind, err)
	}
	return int(tag.RowsAffected()), nil
}

// CauseRosterChanged is the cause a trade.cancelled notice's payload names
// when a Roster Manager's change or removal of the shift cancelled the
// listing (migration 0024).
const CauseRosterChanged = "roster_changed"

// RosterChanged tells each active person of personIDs, once, that the
// listing of shift shiftID was cancelled because a Roster Manager changed
// or removed the shift (AC-64), and returns how many it told. The notice
// is a trade.cancelled one that keeps the shift as it is now, since the
// change that follows, or the removal, would otherwise leave it naming a
// different shift, or none. A shift or person that is not the
// organisation's tells no one; an ID that is not a UUID returns an error
// wrapping db.ErrNotFound.
func RosterChanged(ctx context.Context, tx pgx.Tx, shiftID string, personIDs []string) (int, error) {
	if err := db.CheckID(shiftID); err != nil {
		return 0, fmt.Errorf("notify roster changed: %w", err)
	}
	for _, id := range personIDs {
		if err := db.CheckID(id); err != nil {
			return 0, fmt.Errorf("notify roster changed: person: %w", err)
		}
	}
	if len(personIDs) == 0 {
		return 0, nil
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO notifications (person_id, kind, shift_id, payload, push_state)
		SELECT p.id, $2, s.id,
		       jsonb_build_object('cause', $5::text, 'date', s.shift_date::text, 'code', t.code, 'label', t.label,
		                          'unit', u.name),
		       $4
		FROM persons p
		JOIN shifts s ON s.org_id = p.org_id AND s.id = $1
		JOIN shift_types t ON t.org_id = s.org_id AND t.id = s.shift_type_id
		JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		WHERE p.id = ANY ($3::uuid[]) AND p.active`,
		shiftID, string(KindTradeCancelled), personIDs, pushState(KindTradeCancelled), CauseRosterChanged)
	if err != nil {
		return 0, fmt.Errorf("notify roster changed: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// rosterChangePayload is a trade.cancelled notice's payload (migration
// 0024).
type rosterChangePayload struct {
	Cause string `json:"cause"`
	Shift
}

// RosterChangeOf returns the shift a trade.cancelled notice's payload
// keeps, or nil for a notice of another kind, or with no payload. A
// payload that does not read as a roster change, which only a hand-written
// row can have (migration 0024), also returns nil, so that the notice
// reads as a plain cancellation rather than hide every other notice.
func RosterChangeOf(kind Kind, payload []byte) *Shift {
	if kind != KindTradeCancelled || len(payload) == 0 {
		return nil
	}
	var p rosterChangePayload
	if json.Unmarshal(payload, &p) != nil || p.Cause != CauseRosterChanged {
		return nil
	}
	return &p.Shift
}

// MaxDigested is the most listings one digest names; Digest counts the
// rest.
const MaxDigested = 10

// digestPayload is a digest's payload column (migration 0021).
type digestPayload struct {
	ShiftIDs []string `json:"shiftIds"`
	Total    int      `json:"total"`
}

// Digest gives active person personID their daily digest (AC-49): the
// first MaxDigested of shiftIDs, the shifts of the listings they can book,
// soonest first, and how many there are in all. A shift given more than
// once is named and counted once, where it was first given. It reports
// whether it gave one: an empty shiftIDs or an inactive person gives none.
// An ID that is not a UUID returns an error wrapping db.ErrNotFound.
func Digest(ctx context.Context, tx pgx.Tx, personID string, shiftIDs []string) (bool, error) {
	if err := db.CheckID(personID); err != nil {
		return false, fmt.Errorf("notify digest: %w", err)
	}
	for _, id := range shiftIDs {
		if err := db.CheckID(id); err != nil {
			return false, fmt.Errorf("notify digest: shift: %w", err)
		}
	}
	shiftIDs = distinct(shiftIDs)
	if len(shiftIDs) == 0 {
		return false, nil
	}
	// The error is ignored because a struct of strings and an int always
	// marshals.
	payload, _ := json.Marshal(digestPayload{ShiftIDs: shiftIDs[:min(len(shiftIDs), MaxDigested)], Total: len(shiftIDs)})
	tag, err := tx.Exec(ctx, `
		INSERT INTO notifications (person_id, kind, payload, push_state)
		SELECT p.id, $2, $3, $4 FROM persons p WHERE p.id = $1 AND p.active`,
		personID, string(KindDigest), payload, pushState(KindDigest))
	if err != nil {
		return false, fmt.Errorf("notify digest: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// distinct returns ids without repeats, each where it first appears. A
// UUID is the same in either case.
func distinct(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if key := strings.ToLower(id); !seen[key] {
			seen[key] = true
			out = append(out, id)
		}
	}
	return out
}

// DigestShifts returns the shift IDs digest notice id names, in its order,
// and how many listings it counted. A notice that is not a digest, or not
// the organisation's, names none.
func DigestShifts(ctx context.Context, tx pgx.Tx, id string) (shiftIDs []string, total int, err error) {
	if db.CheckID(id) != nil {
		return nil, 0, nil
	}
	var raw []byte
	err = tx.QueryRow(ctx, "SELECT payload FROM notifications WHERE id = $1 AND kind = $2", id, string(KindDigest)).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("read digest: %w", err)
	}
	var p digestPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, 0, fmt.Errorf("read digest: %w", err)
	}
	return p.ShiftIDs, p.Total, nil
}

// List returns MaxListed of person personID's notices, unread first, then
// newest first, and how many of all theirs are unread. Listing unread
// notices first means none is out of reach: once the listed ones are
// marked read, the next List shows the older unread ones (AC-10).
func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unread int, err error) {
	if err := db.CheckID(personID); err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT n.id::text, n.kind, coalesce(n.roster_id::text, ''), coalesce(r.unit_id::text, ''),
		       coalesce(to_char(r.month, 'YYYY-MM'), ''), coalesce(n.shift_id::text, ''),
		       coalesce((n.payload->>'total')::int, 0), n.payload, n.created_at, n.read_at
		FROM notifications n
		LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
		WHERE n.person_id = $1
		ORDER BY n.read_at IS NULL DESC, n.created_at DESC, n.id DESC
		LIMIT $2`, personID, MaxListed)
	if err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notice, error) {
		var n Notice
		var payload []byte
		var read *time.Time
		if err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.ShiftID, &n.Count, &payload,
			&n.CreatedAt, &read); err != nil {
			return n, err
		}
		if read != nil {
			n.ReadAt = *read
		}
		n.RosterChange = RosterChangeOf(n.Kind, payload)
		return n, nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE person_id = $1 AND read_at IS NULL",
		personID).Scan(&unread); err != nil {
		return nil, 0, fmt.Errorf("count unread notices: %w", err)
	}
	return list, unread, nil
}

// MarkRead marks those of ids that are person personID's unread notices as
// read, and returns how many it marked. IDs of other people's notices, of
// none, or that are not UUIDs are passed over.
func MarkRead(ctx context.Context, tx pgx.Tx, personID string, ids []string) (int, error) {
	if err := db.CheckID(personID); err != nil {
		return 0, fmt.Errorf("mark notices read: %w", err)
	}
	valid := make([]string, 0, len(ids))
	for _, id := range ids {
		if db.CheckID(id) == nil {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		return 0, nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE person_id = $1 AND id = ANY ($2::uuid[]) AND read_at IS NULL`, personID, valid)
	if err != nil {
		return 0, fmt.Errorf("mark notices read: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
