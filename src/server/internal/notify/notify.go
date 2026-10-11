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

// Done counts what a round did.
type Done struct {
	Pushed
}

func (d *Done) add(o Done) {
	d.Sent += o.Sent
	d.Unlinked += o.Unlinked
	d.NoChannel += o.NoChannel
	d.Failed += o.Failed
	d.Retrying += o.Retrying
}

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
// each on its own, so that one organisation's failure leaves the others'
// work done. It stops before the next organisation once ctx ends, and
// returns what it did and every failure.
func Round(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, orgs []string) (Done, error) {
	var done Done
	var errs []error
	for _, id := range orgs {
		if ctx.Err() != nil {
			break
		}
		p, err := PushOrg(ctx, pool, id, cfg.Messenger, cfg.AppURL, now)
		done.add(Done{Pushed: p})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return done, errors.Join(errs...)
}

// OrgLister returns the organisations with work at now.
type OrgLister func(ctx context.Context, now time.Time) ([]string, error)

// Start runs a round for the organisations due lists at once and then
// every interval, with clock's time, until ctx ends. It logs what each
// round sent or failed, and its errors, a panic among them, and carries
// on. A nil due lists every organisation DueOrgs finds. It returns a
// function that waits for it to stop, so the caller closes pool only after
// it has.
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
			d, err := roundOnce(ctx, pool, cfg, clock(), due)
			if d != (Done{}) {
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

// roundOnce runs a round for the organisations due lists at now. It
// returns a panic in the round as an error, since nothing above the
// notifier's goroutine would recover it and the process would end.
func roundOnce(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, due OrgLister) (d Done, err error) {
	defer func() {
		if r := recover(); r != nil {
			d, err = Done{}, fmt.Errorf("notify round panicked: %v", r)
		}
	}()
	orgs, err := due(ctx, now)
	if err != nil {
		return Done{}, err
	}
	return Round(ctx, pool, cfg, now, orgs)
}
