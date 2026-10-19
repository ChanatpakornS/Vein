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
	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
)

// Every is how often the server looks for people to anonymise and sign-ins
// to clear: a person is anonymised within an hour of the year after their
// deactivation, and a session or a LINE link request deleted within an hour
// of the day after it expired.
const Every = time.Hour

// anonymiseLapsed erases an organisation's lapsed people in tx at now; a
// test replaces it to make an organisation fail.
var anonymiseLapsed = AnonymiseLapsed

// finishFor is how long an organisation in progress when the anonymiser's
// context ends has to finish and commit; a test shortens it.
var finishFor = 10 * time.Second

// AnonymiseOrgs anonymises the lapsed people of each organisation of orgs
// at now, as AnonymiseLapsed does, each in its own transaction, so one
// organisation's failure, a panic among them, leaves the others' erasures.
// An organisation whose people fail to erase only in part commits those it
// erased. Once ctx ends it lets the organisation in progress finish and
// commit, for at most finishFor, and stops before the next, returning an
// error that names it and wraps ctx's error. It returns how many it erased
// and every failure, naming its organisation.
func AnonymiseOrgs(ctx context.Context, pool *db.AppPool, now time.Time, orgs []string) (int, error) {
	total := 0
	var errs []error
	for i, id := range orgs {
		if ctx.Err() != nil {
			errs = append(errs, fmt.Errorf("anonymise: stopped before organisation %s, %d of %d left: %w",
				id, len(orgs)-i, len(orgs), ctx.Err()))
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

// errUnfinished ends an organisation's transaction that has not finished
// finishFor after the anonymiser's context ended.
var errUnfinished = errors.New("did not finish in time after shutdown")

// anonymiseOrg anonymises organisation orgID's lapsed people at now in
// one transaction, and returns how many it erased. The people that fail on
// their own leave the others' erasures to be committed and counted, and are
// returned as the error; a failure that stops the transaction committing
// erases no one. A panic is returned as its error, its stack with it. The
// transaction does not end with ctx, so a shutdown does not roll back
// what it erased: it has finishFor after ctx ends to commit, and is then
// rolled back with an error that is not ctx's.
func anonymiseOrg(ctx context.Context, pool *db.AppPool, orgID string, now time.Time) (n int, err error) {
	defer recovered("anonymise organisation "+orgID, &n, &err)
	// Read now: the AfterFunc can still be running once this returns.
	finish := finishFor
	wctx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	defer cancel(nil)
	stop := context.AfterFunc(ctx, func() {
		t := time.NewTimer(finish)
		defer t.Stop()
		select {
		case <-t.C:
			cancel(errUnfinished)
		case <-wctx.Done():
		}
	})
	defer stop()
	var failed error
	err = db.InOrg(wctx, pool, orgID, func(tx pgx.Tx) error {
		// AnonymiseLapsed rolls each failed erasure back to its savepoint,
		// so what it erased is committed despite its error.
		n, failed = anonymiseLapsed(wctx, tx, now)
		return nil
	})
	if err != nil {
		if errors.Is(context.Cause(wctx), errUnfinished) {
			// Not wrapped: it is a failure to log, not a cancellation.
			return 0, fmt.Errorf("anonymise organisation %s: %w within %v: %v", orgID, errUnfinished, finishFor,
				errors.Join(failed, err))
		}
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

// OrgLister returns the organisations to anonymise in, and to clear the
// expired sign-ins of, at now.
type OrgLister func(ctx context.Context, now time.Time) ([]string, error)

// StartAnonymiser anonymises the lapsed people of the organisations due
// lists (AC-61), and then deletes their sessions and LINE link requests
// that expired more than SignInGrace ago (AC-67), at once and then every
// interval, with clock's time, until ctx ends. It logs how many people it
// erased and how many sign-ins it deleted, each if any, and its failures,
// a panic among them with its stack, and carries on; once ctx ends it
// leaves out only the errors of the shutdown itself. A nil due lists every
// organisation DueOrgs finds. It returns a function that waits for it to
// stop, so the caller closes pool only after it has. It refuses an
// interval that is not positive: it logs the error, runs no round, and
// returns a function that returns at once.
func StartAnonymiser(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time,
	due OrgLister, log *slog.Logger) (wait func()) {
	ctx = logging.WithLogger(ctx, log)
	if interval <= 0 {
		logging.Error(ctx, "pdpa: anonymiser not started: its interval must be positive", nil, logging.Interval(interval))
		return func() {}
	}
	if due == nil {
		due = func(ctx context.Context, now time.Time) ([]string, error) { return DueOrgs(ctx, pool, now) }
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			now := clock()
			orgs, n, err := anonymiseOnce(ctx, pool, now, due)
			if n > 0 {
				logging.Info(ctx, "pdpa: anonymised people", logging.Count(n))
			}
			if err := failures(ctx, err); err != nil {
				logging.Error(ctx, "pdpa: anonymise", err)
			}
			n, err = clearOnce(ctx, pool, now, orgs)
			if n > 0 {
				logging.Info(ctx, "pdpa: cleared expired sign-ins", logging.Count(n))
			}
			if err := failures(ctx, err); err != nil {
				logging.Error(ctx, "pdpa: clear expired sign-ins", err)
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

// failures returns err, a round's errors, without those of ctx ending:
// once ctx has ended, it drops each of err's joined errors that is a
// cancellation or ctx's error, and keeps the rest.
func failures(ctx context.Context, err error) error {
	if err == nil || ctx.Err() == nil {
		return err
	}
	errs := []error{err}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		errs = j.Unwrap()
	}
	var kept []error
	for _, e := range errs {
		if errors.Is(e, context.Canceled) || errors.Is(e, ctx.Err()) {
			continue
		}
		kept = append(kept, e)
	}
	return errors.Join(kept...)
}

// anonymiseOnce anonymises in the organisations due lists at now, and
// returns them. It returns a panic outside an organisation, in due, as an
// error with its stack, since nothing above the anonymiser's goroutine
// would recover it and the process would end.
func anonymiseOnce(ctx context.Context, pool *db.AppPool, now time.Time, due OrgLister) (orgs []string, n int, err error) {
	defer recovered("anonymise round", &n, &err)
	if orgs, err = due(ctx, now); err != nil {
		return nil, 0, err
	}
	n, err = AnonymiseOrgs(ctx, pool, now, orgs)
	return orgs, n, err
}

// clearOnce clears the expired sign-ins of orgs at now, as clearOrgs does.
// It returns a panic as an error with its stack, as anonymiseOnce does.
func clearOnce(ctx context.Context, pool *db.AppPool, now time.Time, orgs []string) (n int, err error) {
	defer recovered("clear expired sign-ins round", &n, &err)
	return clearOrgs(ctx, pool, now, orgs)
}
