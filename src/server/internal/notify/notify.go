// Package notify does the notification work no request does (AC-47 to
// AC-49): it pushes the notices waiting in the outbox to people's linked
// LINE accounts, a notice to a person without LINE staying in the app
// (AC-10). A loop in vein-api serve runs it for every organisation with
// work.
package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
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
// leaves the others' work done. It stops before the next organisation once
// ctx ends, and returns what it did and every failure. It works at now
// throughout, as a test does; Start reads its clock for each organisation
// and each outcome instead.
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
		p, err := pushOrgSafe(ctx, pool, id, cfg, clock)
		done.add(p)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return done, errors.Join(errs...)
}

// pushOrgSafe is pushOrg for organisation orgID, with a panic returned as
// the organisation's error, its stack with it, so that the organisations
// after it are still pushed.
func pushOrgSafe(ctx context.Context, pool *db.AppPool, orgID string, cfg Config, clock func() time.Time) (p Pushed,
	err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("push organisation %s panicked: %v\n%s", orgID, r, debug.Stack())
		}
	}()
	return pushOrg(ctx, pool, orgID, cfg.Messenger, cfg.AppURL, clock)
}

// OrgLister returns the organisations with work at now.
type OrgLister func(ctx context.Context, now time.Time) ([]string, error)

// Start runs a round for the organisations due lists at once and then
// every interval, reading clock for the list, each organisation's claim and
// each outcome, until ctx ends. It logs what each round sent or failed,
// and its errors, a panic among them with its stack, and carries on. A nil
// due lists every organisation DueOrgs finds. It returns a function that
// waits for it to stop, so the caller closes pool only after it has.
func Start(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time, cfg Config,
	due OrgLister, log *slog.Logger) (wait func()) {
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
				log.InfoContext(ctx, "notify: round", "sent", d.Sent, "unlinked", d.Unlinked, "noChannel", d.NoChannel,
					"failed", d.Failed, "retrying", d.Retrying)
			}
			if err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "notify: round", "err", err)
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
	defer func() {
		if r := recover(); r != nil {
			d, err = Pushed{}, fmt.Errorf("notify round panicked: %v\n%s", r, debug.Stack())
		}
	}()
	orgs, err := due(ctx, clock())
	if err != nil {
		return Pushed{}, err
	}
	return round(ctx, pool, cfg, clock, orgs)
}
