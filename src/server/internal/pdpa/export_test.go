package pdpa

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// ReplaceAnonymiseLapsed makes the anonymiser erase each organisation's
// lapsed people with fn in place of AnonymiseLapsed, until t ends. A test
// that starts the anonymiser with StartAnonymiser must call the function
// it returns, to wait for it to stop, before t ends, as t's cleanup
// restores AnonymiseLapsed while a running anonymiser may still read it.
func ReplaceAnonymiseLapsed(t *testing.T, fn func(ctx context.Context, tx pgx.Tx, now time.Time) (int, error)) {
	t.Helper()
	before := anonymiseLapsed
	anonymiseLapsed = fn
	t.Cleanup(func() { anonymiseLapsed = before })
}

// SetFinishFor gives an organisation in progress when the anonymiser's
// context ends d to finish, until t ends. The same caution as for
// ReplaceAnonymiseLapsed applies.
func SetFinishFor(t *testing.T, d time.Duration) {
	t.Helper()
	before := finishFor
	finishFor = d
	t.Cleanup(func() { finishFor = before })
}
