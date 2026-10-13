package line

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-08: a channel the database refuses, past the Go checks, is
// ErrInvalidChannel, and no database error saving a channel carries the
// failing row, which holds the secret and token, into an error.
func TestAC08SaveChannelKeepsTheDatabasesDetailOut(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	const secret = "0123456789abcdef0123456789abcdef"
	for _, c := range []struct {
		name    string
		ch      Channel
		invalid bool
	}{
		{"AC-08/a secret the database refuses is ErrInvalidChannel",
			Channel{LoginChannelID: "1650000000", LoginChannelSecret: "NOT-HEX-" + secret[8:], MessagingToken: "abcdefghijklmnopqrstuvwxyz"}, true},
		{"AC-08/a token the database cannot store carries no detail",
			Channel{LoginChannelID: "1650000000", LoginChannelSecret: secret, MessagingToken: "abcdefghij\x00klmnopqrstuvwxyz"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.ch.ConnectedAt = time.Now()
			if err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				return saveChannel(ctx, tx, c.ch)
			}); err == nil {
				t.Fatal("saved")
			} else {
				if errors.Is(err, ErrInvalidChannel) != c.invalid {
					t.Errorf("err = %v, ErrInvalidChannel %v", err, c.invalid)
				}
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) {
					t.Errorf("err wraps the database's error %+v", pgErr)
				}
				for _, v := range []string{secret[8:], "klmnopqrst"} {
					if strings.Contains(err.Error(), v) {
						t.Errorf("err %q carries a credential", err)
					}
				}
			}
		})
	}
}
