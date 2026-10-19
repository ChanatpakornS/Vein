// Package notify does the notification work no request does (AC-47 to
// AC-49): it reminds whoever a trade waits on 12 hours before its cutoff,
// gives the daily digests that are due, and pushes the notices waiting in
// the outbox to people's linked LINE accounts, a notice to a person
// without LINE staying in the app (AC-10).
// A loop in vein-api serve runs it for every organisation with work.
package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// Every is how often the server looks for notification work.
const Every = 30 * time.Second

// Config is what the notifier sends with.
type Config struct {
	// Messenger sends to LINE; nil pushes nothing, and the notices wait in
	// the app, as when serve runs without VEIN_LINE_PUSH.
	Messenger line.Messenger
	// AppURL returns the app's address at organisation slug's subdomain,
	// with no trailing slash, such as https://wattana.vein.example.
	AppURL func(slug string) string
}

// ErrNoAppURL is a notifier with a Messenger but no AppURL to link to.
var ErrNoAppURL = errors.New("notify: a Messenger needs an AppURL")

// DueOrgs returns the organisations with notification work at now,
// through orgs_with_notice_work (migration 0021), which row-level
// security does not hide them from.
func DueOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	var ids []string
	if err := pool.QueryRow(ctx, "SELECT public.orgs_with_notice_work($1)::text[]", now).Scan(&ids); err != nil {
		return nil, fmt.Errorf("organisations with notification work: %w", err)
	}
	return ids, nil
}

// Round does the notification work of each organisation of orgs at now,
// each on its own, so that one organisation's failure, a panic among them,
// leaves the others' work done: it gives the reminders due, in one
// transaction, then the digests due, in another, and then pushes the
// notices waiting, those reminders and digests among them; a failed
// reminder or digest leaves the rest to go ahead. It stops before the
// next organisation once ctx ends, and returns what it did and every
// failure. It works at now throughout, as a test does; Start reads its
// clock for each organisation and each outcome instead.
func Round(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, orgs []string) (Pushed, error) {
	return round(ctx, pool, cfg, fixed(now), orgs)
}

// fixed is a clock that always reads now.
func fixed(now time.Time) func() time.Time { return func() time.Time { return now } }

// round is Round with clock read for each organisation's claim and each
// outcome, so that a long round neither claims with a deadline already
// past nor stamps a push with the time the round began.
func round(ctx context.Context, pool *db.AppPool, cfg Config, clock func() time.Time, orgs []string) (Pushed, error) {
	if cfg.Messenger != nil && cfg.AppURL == nil {
		return Pushed{}, ErrNoAppURL
	}
	var done Pushed
	var errs []error
	for _, id := range orgs {
		if ctx.Err() != nil {
			break
		}
		p, err := orgRound(ctx, pool, id, cfg, clock)
		done.add(p)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return done, errors.Join(errs...)
}

// remindDue gives the reminders due in tx at now; a test replaces it to
// make reminding fail.
var remindDue = trade.RemindDue

// digestDue gives the digests due in tx at now; a test replaces it to
// make digests fail.
var digestDue = trade.DigestDue

// orgRound does organisation orgID's notification work at clock's time:
// it gives the reminders due, then the digests due, and then pushes. A
// failed reminder or digest, a panic among them, leaves the rest to go
// ahead, and every failure is returned.
func orgRound(ctx context.Context, pool *db.AppPool, orgID string, cfg Config, clock func() time.Time) (Pushed, error) {
	reminded, remindErr := remindOrgSafe(ctx, pool, orgID, clock)
	digests, digestErr := digestOrgSafe(ctx, pool, orgID, clock)
	p, pushErr := pushOrgSafe(ctx, pool, orgID, cfg, clock)
	p.Reminded, p.Digests = reminded, digests
	return p, errors.Join(remindErr, digestErr, pushErr)
}

// digestOrgSafe gives organisation orgID's digests due at clock's time in
// one transaction (AC-49), and returns how many it gave. Digests that fail
// on their own (trade.ErrNotDigested) leave the others' to be committed,
// counted and pushed, and are returned as the error; any other failure
// rolls the transaction back and gives none. An organisation whose time
// zone cannot be loaded (*trade.ZoneError) gives none, and is logged as a
// warning naming it and the zone, not returned as a failure: its spent day
// is committed, so that comes once a day (AC-66). A panic is returned as
// its error, its stack with it.
func digestOrgSafe(ctx context.Context, pool *db.AppPool, orgID string, clock func() time.Time) (n int, err error) {
	defer recovered("digest organisation "+orgID, &n, &err)
	var failed error
	var zone *trade.ZoneError
	err = db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
		var err error
		n, err = digestDue(ctx, tx, clock())
		switch {
		case errors.As(err, &zone):
			return nil
		case errors.Is(err, trade.ErrNotDigested):
			failed = err
			return nil
		}
		return err
	})
	if zone != nil {
		logging.Warn(ctx, "notify: digest: time zone cannot be loaded", logging.Org(orgID), logging.TimeZone(zone.Zone))
	}
	if err != nil {
		return 0, fmt.Errorf("digest organisation %s: %w", orgID, err)
	}
	if failed != nil {
		return n, fmt.Errorf("digest organisation %s: %w", orgID, failed)
	}
	return n, nil
}

// remindOrgSafe gives organisation orgID's reminders due at clock's time
// in one transaction (AC-47), and returns how many listings it reminded
// about. Listings that fail on their own (trade.ErrNotReminded) leave the
// others' reminders to be committed, counted and pushed, and are returned
// as the error; any other failure rolls the transaction back and reminds
// about none. A panic is returned as its error, its stack with it.
func remindOrgSafe(ctx context.Context, pool *db.AppPool, orgID string, clock func() time.Time) (n int, err error) {
	defer recovered("remind organisation "+orgID, &n, &err)
	var failed error
	err = db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
		var err error
		n, err = remindDue(ctx, tx, clock())
		if errors.Is(err, trade.ErrNotReminded) {
			failed = err
			return nil
		}
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("remind organisation %s: %w", orgID, err)
	}
	if failed != nil {
		return n, fmt.Errorf("remind organisation %s: %w", orgID, failed)
	}
	return n, nil
}

// pushOrgSafe is pushOrg for organisation orgID, with a panic returned as
// the organisation's error, its stack with it, so that the organisations
// after it are still pushed.
func pushOrgSafe(ctx context.Context, pool *db.AppPool, orgID string, cfg Config, clock func() time.Time) (p Pushed,
	err error) {
	defer recovered("push organisation "+orgID, &p, &err)
	return pushOrg(ctx, pool, orgID, cfg.Messenger, cfg.AppURL, clock)
}

// recovered, deferred, turns a panic in what into its caller's error,
// with its stack, and zeroes the caller's result. It must be the deferred
// function itself, as recover stops a panic only there.
func recovered[T any](what string, result *T, err *error) {
	if r := recover(); r != nil {
		var zero T
		*result, *err = zero, fmt.Errorf("%s panicked: %v\n%s", what, r, debug.Stack())
	}
}

// OrgLister returns the organisations with work at now.
type OrgLister func(ctx context.Context, now time.Time) ([]string, error)

// Start runs a round for the organisations due lists at once and then
// every interval, reading clock for the list, each organisation's claim and
// each outcome, until ctx ends. It logs what each round reminded, gave as
// digests, sent or failed, and its errors, a panic among them with its
// stack, and carries on. A nil due lists every organisation DueOrgs finds.
// It returns a function that waits for it to stop, so the caller closes
// pool only after it has.
func Start(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time, cfg Config,
	due OrgLister, log *slog.Logger) (wait func()) {
	ctx = logging.WithLogger(ctx, log)
	if due == nil {
		due = func(ctx context.Context, now time.Time) ([]string, error) { return DueOrgs(ctx, pool, now) }
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			d, err := roundOnce(ctx, pool, cfg, clock, due)
			if d != (Pushed{}) {
				logging.Info(ctx, "notify: round", "reminded", d.Reminded, "digests", d.Digests, "sent", d.Sent, "unlinked", d.Unlinked,
					"no_channel", d.NoChannel, "failed", d.Failed, "retrying", d.Retrying)
			}
			if err != nil && ctx.Err() == nil {
				logging.Error(ctx, "notify: round", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return func() { <-done }
}

// roundOnce runs a round for the organisations due lists at clock's time.
// It returns a panic outside an organisation's push, in due, as an error
// with its stack, since nothing above the notifier's goroutine would
// recover it and the process would end.
func roundOnce(ctx context.Context, pool *db.AppPool, cfg Config, clock func() time.Time, due OrgLister) (d Pushed,
	err error) {
	defer recovered("notify round", &d, &err)
	orgs, err := due(ctx, clock())
	if err != nil {
		return Pushed{}, err
	}
	return round(ctx, pool, cfg, clock, orgs)
}
