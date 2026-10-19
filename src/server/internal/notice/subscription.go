package notice

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// DefaultDigestAt is when a digest is sent unless the person picks
// another time (AC-49), local time in the organisation's time zone.
const DefaultDigestAt = "18:00"

// ErrInvalidDigestTime reports a digest time that is not HH:MM, 00:00 to
// 23:59.
var ErrInvalidDigestTime = errors.New("the digest time is HH:MM, 00:00 to 23:59")

var digestTime = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Subscription is a person's choice about the daily digest (AC-49).
type Subscription struct {
	// Subscribed says the person opted in.
	Subscribed bool
	// At is when their digest is sent, HH:MM local time; DefaultDigestAt
	// for someone who has not opted in.
	At string
}

// CheckDigestTime returns ErrInvalidDigestTime unless at is HH:MM, 00:00
// to 23:59.
func CheckDigestTime(at string) error {
	if !digestTime.MatchString(at) {
		return ErrInvalidDigestTime
	}
	return nil
}

// GetSubscription returns person personID's digest subscription in the
// organisation tx is scoped to; someone who has not opted in, or of
// another organisation, is not subscribed.
func GetSubscription(ctx context.Context, tx pgx.Tx, personID string) (Subscription, error) {
	if db.CheckID(personID) != nil {
		return Subscription{At: DefaultDigestAt}, nil
	}
	s := Subscription{Subscribed: true}
	err := tx.QueryRow(ctx, "SELECT to_char(send_at, 'HH24:MI') FROM digest_subscriptions WHERE person_id = $1", personID).
		Scan(&s.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return Subscription{At: DefaultDigestAt}, nil
	}
	if err != nil {
		return Subscription{}, fmt.Errorf("get digest subscription: %w", err)
	}
	return s, nil
}

// Subscribe opts person personID in to the daily digest at at, HH:MM
// local time, or changes the time of their subscription (AC-49). Opting in
// is stamped by the database's clock, which stamps the listings the first
// digest compares it with, never by the app server's: now is not used.
// Changing the time keeps what the last digest covered, so no listing is
// listed twice. A malformed time returns ErrInvalidDigestTime, and a
// person who is not the organisation's an error wrapping db.ErrNotFound.
// It writes in a savepoint, so a refusal leaves tx usable.
func Subscribe(ctx context.Context, tx pgx.Tx, personID, at string, _ time.Time) error {
	if err := CheckDigestTime(at); err != nil {
		return err
	}
	if err := db.CheckID(personID); err != nil {
		return fmt.Errorf("subscribe to the digest: %w", err)
	}
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO digest_subscriptions (person_id, send_at, opted_in_at) VALUES ($1, $2::time, now())
			ON CONFLICT (org_id, person_id) DO UPDATE SET send_at = EXCLUDED.send_at`, personID, at)
		if db.ConstraintViolated(err, "digest_subscriptions_person_fk") {
			return fmt.Errorf("subscribe to the digest: person: %w", db.ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("subscribe to the digest: %w", err)
		}
		return nil
	})
}

// Unsubscribe opts person personID out of the daily digest, and reports
// whether they had opted in.
func Unsubscribe(ctx context.Context, tx pgx.Tx, personID string) (bool, error) {
	if db.CheckID(personID) != nil {
		return false, nil
	}
	tag, err := tx.Exec(ctx, "DELETE FROM digest_subscriptions WHERE person_id = $1", personID)
	if err != nil {
		return false, fmt.Errorf("unsubscribe from the digest: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// DueDigest is a subscription whose digest is due.
type DueDigest struct {
	PersonID string
	// Since is the instant the digest lists listings created after: when
	// the last digest looked, or when the person opted in.
	Since time.Time
}

// LockDueDigests returns the subscriptions of the organisation tx is
// scoped to whose digest is due on date, YYYY-MM-DD, at clock, HH:MM, both
// local: whose time has come and that have had no digest that day. It
// locks them until tx ends, skipping those another transaction holds.
func LockDueDigests(ctx context.Context, tx pgx.Tx, date, clock string) ([]DueDigest, error) {
	rows, err := tx.Query(ctx, `
		SELECT person_id::text, coalesce(covered_until, opted_in_at) FROM digest_subscriptions
		WHERE send_at <= $2::time AND (last_sent_on IS NULL OR last_sent_on < $1::date)
		ORDER BY person_id
		FOR UPDATE SKIP LOCKED`, date, clock)
	if err != nil {
		return nil, fmt.Errorf("due digests: %w", err)
	}
	due, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (DueDigest, error) {
		var d DueDigest
		err := row.Scan(&d.PersonID, &d.Since)
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("due digests: %w", err)
	}
	return due, nil
}

// SpendDigestDay records, for every subscription of the organisation tx is
// scoped to, that its digest of the day it is at now was had, though none
// was given, and returns how many it changed: the day is local where
// PostgreSQL knows the organisation's time zone, and UTC where it does not
// or where the zone is localtime or posixrules, which the server refuses
// by name, as orgs_with_notice_work reads it (migration 0027). The digest
// of an organisation whose zone the server cannot load is never given
// (AC-66), and a spent day keeps the notifier from meeting it again that
// day. What the last digest covered is kept, so the next one given lists
// everything since.
func SpendDigestDay(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE digest_subscriptions d SET last_sent_on = s.day
		FROM (SELECT CASE WHEN o.time_zone NOT IN ('localtime', 'posixrules')
		                       AND o.time_zone IN (SELECT z.name FROM pg_catalog.pg_timezone_names z)
		                  THEN ($1::timestamptz AT TIME ZONE o.time_zone)::date
		                  ELSE ($1::timestamptz AT TIME ZONE 'UTC')::date END AS day
		      FROM orgs o WHERE o.id = current_org_id()) s
		WHERE d.last_sent_on IS NULL OR d.last_sent_on < s.day`, now)
	if err != nil {
		return 0, fmt.Errorf("spend digest day: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// DigestSent records that person personID's digest of date, YYYY-MM-DD
// local, looked at listings up to until, whether or not it listed any.
// Recording a digest that listed nothing matters as much: until the day
// is recorded, the subscription stays due, and the notifier finds its
// organisation again at every tick (orgs_with_notice_work).
func DigestSent(ctx context.Context, tx pgx.Tx, personID, date string, until time.Time) error {
	if _, err := tx.Exec(ctx, "UPDATE digest_subscriptions SET last_sent_on = $2::date, covered_until = $3 WHERE person_id = $1",
		personID, date, until); err != nil {
		return fmt.Errorf("record digest: %w", err)
	}
	return nil
}
