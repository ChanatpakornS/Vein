package pdpa

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// ReplaceAnonymiseLapsed makes the anonymiser erase each organisation's
// lapsed people with fn in place of AnonymiseLapsed, until t ends.
func ReplaceAnonymiseLapsed(t *testing.T, fn func(ctx context.Context, tx pgx.Tx, now time.Time) (int, error)) {
	t.Helper()
	before := anonymiseLapsed
	anonymiseLapsed = fn
	t.Cleanup(func() { anonymiseLapsed = before })
}
