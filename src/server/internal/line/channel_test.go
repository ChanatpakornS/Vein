package line_test

import (
	"context"
	"errors"
	"fmt"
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
		if _, removed, err := line.RemoveChannel(ctx, tx); err != nil || removed {
			t.Errorf("AC-58: B removed %v, %v; want nothing", removed, err)
		}
		return nil
	})
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		id, removed, err := line.RemoveChannel(ctx, tx)
		if err == nil && (!removed || id != "1650000001") {
			t.Errorf("RemoveChannel = %q, %v; want A's channel 1650000001 removed", id, removed)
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

// AC-08: clearing the links removes every link of the organisation, and
// only its own.
func TestAC08ClearLinksRemovesTheOrganisationsLinks(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newSignedIn(t, pool), newSignedIn(t, pool)
	link := func(s signedIn, n int) {
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			for i, id := range []string{s.ann.ID, s.bee.ID} {
				if _, err := line.Link(ctx, tx, id, fmt.Sprintf("U%032x", n+i), t0, t0); err != nil {
					return err
				}
			}
			return nil
		})
	}
	link(a, 1)
	link(b, 1)
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		n, err := line.ClearLinks(ctx, tx)
		if err == nil && n != 2 {
			t.Errorf("ClearLinks = %d, want 2", n)
		}
		return err
	})
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		linked, err := line.Linked(ctx, tx, b.ann.ID)
		if err == nil && !linked {
			t.Error("AC-58: clearing A's links cleared B's")
		}
		return err
	})
}
