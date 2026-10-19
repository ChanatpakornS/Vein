package pdpa

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// SignInGrace is how long Vein keeps a session or a LINE link request
// after it expires; the anonymiser's round deletes those that expired
// earlier (AC-67).
const SignInGrace = 24 * time.Hour

// ClearExpiredSignIns deletes, in the organisation tx is scoped to, the
// sessions and LINE link requests that expired more than SignInGrace
// before now, and returns how many it deleted. A link request of a session
// it deletes goes with the session and is not counted.
func ClearExpiredSignIns(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	n := 0
	for _, stmt := range []string{
		"DELETE FROM line_link_requests WHERE expires_at < $1",
		"DELETE FROM sessions WHERE expires_at < $1",
	} {
		tag, err := tx.Exec(ctx, stmt, now.Add(-SignInGrace))
		if err != nil {
			return 0, fmt.Errorf("clear expired sign-ins: %w", err)
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

// SignInOrgs returns the organisations with a session or a LINE link
// request that expired more than SignInGrace before now, through
// orgs_with_expired_sign_ins (migration 0028), which row-level security
// does not hide them from.
func SignInOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	var ids []string
	if err := pool.QueryRow(ctx, "SELECT public.orgs_with_expired_sign_ins($1)::text[]", now.Add(-SignInGrace)).
		Scan(&ids); err != nil {
		return nil, fmt.Errorf("organisations with expired sign-ins: %w", err)
	}
	return ids, nil
}

// DueOrgs returns the organisations the anonymiser has work in at now:
// someone to anonymise, as LapsedOrgs finds, or sign-in data to clear, as
// SignInOrgs finds; each once.
func DueOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	lapsed, err := LapsedOrgs(ctx, pool, now)
	if err != nil {
		return nil, err
	}
	expired, err := SignInOrgs(ctx, pool, now)
	if err != nil {
		return nil, err
	}
	ids := slices.Concat(lapsed, expired)
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// clearOrgs clears the expired sign-in data of each organisation of orgs
// at now, as ClearExpiredSignIns does, each in its own transaction, so one
// organisation's failure leaves the others' deletions. Once ctx ends it
// stops before the next organisation, returning an error that names it and
// wraps ctx's error. It returns how many it deleted and every failure,
// naming its organisation.
func clearOrgs(ctx context.Context, pool *db.AppPool, now time.Time, orgs []string) (int, error) {
	total := 0
	var errs []error
	for i, id := range orgs {
		if ctx.Err() != nil {
			errs = append(errs, fmt.Errorf("clear expired sign-ins: stopped before organisation %s, %d of %d left: %w",
				id, len(orgs)-i, len(orgs), ctx.Err()))
			break
		}
		n := 0
		err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
			var err error
			n, err = ClearExpiredSignIns(ctx, tx, now)
			return err
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("clear expired sign-ins of organisation %s: %w", id, err))
			continue
		}
		total += n
	}
	return total, errors.Join(errs...)
}
