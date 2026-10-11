package pdpa

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Every is how often the server looks for people to anonymise: a person
// is anonymised within an hour of the year after their deactivation.
const Every = time.Hour

// anonymiseLapsed erases an organisation's lapsed people in tx at now; a
// test replaces it to make an organisation fail.
var anonymiseLapsed = AnonymiseLapsed

// AnonymiseOrgs anonymises the lapsed people of each organisation of orgs
// at now, as AnonymiseLapsed does, each in its own transaction, so one
// organisation's failure, a panic among them, leaves the others' erasures.
// An organisation whose people fail to erase only in part commits those it
// erased. It stops before the next organisation once ctx ends, and returns
// how many it erased and every failure, naming its organisation.
func AnonymiseOrgs(ctx context.Context, pool *db.AppPool, now time.Time, orgs []string) (int, error) {
	total := 0
	var errs []error
	for _, id := range orgs {
		if ctx.Err() != nil {
			break
		}
		n, err := anonymiseOrg(ctx, pool, id, now)
		total += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// anonymiseOrg anonymises organisation orgID's lapsed people at now in
// one transaction, and returns how many it erased. The people that fail on
// their own leave the others' erasures to be committed and counted, and are
// returned as the error; a failure that stops the transaction committing
// erases no one. A panic is returned as its error, its stack with it.
func anonymiseOrg(ctx context.Context, pool *db.AppPool, orgID string, now time.Time) (n int, err error) {
	defer recovered("anonymise organisation "+orgID, &n, &err)
	var failed error
	err = db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
		// AnonymiseLapsed rolls each failed erasure back to its savepoint,
		// so what it erased is committed despite its error.
		n, failed = anonymiseLapsed(ctx, tx, now)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("anonymise organisation %s: %w", orgID, errors.Join(failed, err))
	}
	if failed != nil {
		return n, fmt.Errorf("anonymise organisation %s: %w", orgID, failed)
	}
	return n, nil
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

// OrgLister returns the organisations to anonymise in at now.
type OrgLister func(ctx context.Context, now time.Time) ([]string, error)

// StartAnonymiser anonymises the lapsed people of the organisations due
// lists at once and then every interval, with clock's time, until ctx ends
// (AC-61). It logs how many it erased, if any, and its failures, a panic
// among them with its stack, and carries on. A nil due lists every
// organisation LapsedOrgs finds. It returns a function that waits for it
// to stop, so the caller closes pool only after it has.
func StartAnonymiser(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time,
	due OrgLister, log *slog.Logger) (wait func()) {
	if due == nil {
		due = func(ctx context.Context, now time.Time) ([]string, error) { return LapsedOrgs(ctx, pool, now) }
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			n, err := anonymiseOnce(ctx, pool, clock(), due)
			if n > 0 {
				log.InfoContext(ctx, "pdpa: anonymised people", "count", n)
			}
			if err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "pdpa: anonymise", "err", err)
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

// anonymiseOnce anonymises in the organisations due lists at now. It
// returns a panic outside an organisation, in due, as an error with its
// stack, since nothing above the anonymiser's goroutine would recover it
// and the process would end.
func anonymiseOnce(ctx context.Context, pool *db.AppPool, now time.Time, due OrgLister) (n int, err error) {
	defer recovered("anonymise round", &n, &err)
	orgs, err := due(ctx, now)
	if err != nil {
		return 0, err
	}
	return AnonymiseOrgs(ctx, pool, now, orgs)
}
