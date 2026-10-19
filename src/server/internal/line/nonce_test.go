package line_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-69: each link request has its own nonce, the one its consent screen
// is given, which Claim returns with the request; it is never the state.
func TestAC69EachLinkRequestHasItsOwnNonce(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newSignedIn(t, pool)
	var ann, bee string
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if ann, err = line.Begin(ctx, tx, s.ann.ID, s.annS.ID, t0); err != nil {
			return err
		}
		bee, err = line.Begin(ctx, tx, s.bee.ID, s.beeS.ID, t0)
		return err
	})
	t.Run("AC-69/the claimed request carries the nonce issued with its state", func(t *testing.T) {
		var r line.Request
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			r, err = line.Claim(ctx, tx, s.annS.ID, ann, t0.Add(time.Minute))
			return err
		})
		if r.Nonce != line.Nonce(ann) {
			t.Errorf("claimed nonce %q, want %q", r.Nonce, line.Nonce(ann))
		}
	})
	t.Run("AC-69/each request's nonce is its own and is not its state", func(t *testing.T) {
		a, b := line.Nonce(ann), line.Nonce(bee)
		if a == b || a == ann || a != line.Nonce(ann) || !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(a) {
			t.Errorf("nonces %q and %q for states %q and %q; want two different, stable, URL-safe values that are not the states", a, b, ann, bee)
		}
	})
}
