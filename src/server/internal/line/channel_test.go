package line_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func validChannel() line.Channel {
	return line.Channel{LoginChannelID: "1650000000", LoginChannelSecret: "0123456789abcdef0123456789abcdef",
		MessagingToken: "eyJhbGciOiJIUzI1NiJ9.token+/=", ConnectedAt: t0}
}

// AC-08: an organisation connects its LINE Official Account, replaces it
// and disconnects it; another organisation never sees it.
func TestAC08AnOrganisationConnectsItsLINEChannel(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newSignedIn(t, pool), newSignedIn(t, pool)
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		if _, err := line.GetChannel(ctx, tx); !errors.Is(err, line.ErrNoChannel) {
			t.Errorf("before connecting: %v, want ErrNoChannel", err)
		}
		ch := validChannel()
		if err := line.SaveChannel(ctx, tx, ch); err != nil {
			return err
		}
		ch.LoginChannelID = "1650000001"
		return line.SaveChannel(ctx, tx, ch)
	})
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		ch, err := line.GetChannel(ctx, tx)
		if err == nil && (ch.LoginChannelID != "1650000001" || !ch.ConnectedAt.Equal(t0)) {
			t.Errorf("channel = %+v, want the replacement", ch)
		}
		return err
	})
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		if _, err := line.GetChannel(ctx, tx); !errors.Is(err, line.ErrNoChannel) {
			t.Errorf("AC-58: B sees a channel: %v", err)
		}
		if removed, err := line.RemoveChannel(ctx, tx); err != nil || removed {
			t.Errorf("AC-58: B removed %v, %v; want nothing", removed, err)
		}
		return nil
	})
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		removed, err := line.RemoveChannel(ctx, tx)
		if err == nil && !removed {
			t.Error("A's channel was not removed")
		}
		return err
	})
	for _, bad := range []func(*line.Channel){
		func(c *line.Channel) { c.LoginChannelID = "abc" },
		func(c *line.Channel) { c.LoginChannelSecret = "0123456789ABCDEF0123456789ABCDEF" },
		func(c *line.Channel) { c.MessagingToken = "short" },
		func(c *line.Channel) { c.MessagingToken = "a token with spaces in it" },
	} {
		ch := validChannel()
		bad(&ch)
		testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
			if err := line.SaveChannel(ctx, tx, ch); !errors.Is(err, line.ErrInvalidChannel) {
				t.Errorf("SaveChannel(%+v) = %v, want ErrInvalidChannel", ch, err)
			}
			return nil
		})
	}
}
