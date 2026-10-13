package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-10: the session says whether LINE can be linked here, so that the app
// prompts a person to link it only when it can be.
func TestAC10TheSessionSaysWhetherLINECanBeLinked(t *testing.T) {
	pool := testdb.New(t)
	available := func(t *testing.T, c *client) bool {
		t.Helper()
		return decodeBody[sessionBody](t, c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)).LineAvailable
	}

	t.Run("AC-10/no channel anywhere", func(t *testing.T) {
		f := newOrgFixture(t, pool, nil)
		if available(t, f.signedIn(t, f.addPerson(t, "L0001", "Ann", f.ward.ID))) {
			t.Error("lineAvailable = true with no channel")
		}
	})

	t.Run("AC-10/the server's channel", func(t *testing.T) {
		f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
		if !available(t, f.signedIn(t, f.addPerson(t, "L0001", "Ann", f.ward.ID))) {
			t.Error("lineAvailable = false with the server's channel")
		}
	})

	t.Run("AC-10/the organisation's own channel", func(t *testing.T) {
		f := newOrgFixture(t, pool, nil)
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			return line.SaveChannel(context.Background(), tx, line.Channel{LoginChannelID: "1234567890",
				LoginChannelSecret: "0123456789abcdef0123456789abcdef", MessagingToken: "abcdefghijklmnopqrstuvwxyz",
				ConnectedAt: f.clock.Now()})
		})
		if !available(t, f.signedIn(t, f.addPerson(t, "L0001", "Ann", f.ward.ID))) {
			t.Error("lineAvailable = false with the organisation's channel")
		}
	})

	t.Run("AC-10/a channel that cannot be read reads as none, and is logged", func(t *testing.T) {
		logs := captureLog(t)
		f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
		c := f.signedIn(t, f.addPerson(t, "L0001", "Ann", f.ward.ID))
		f.srv.(*server).channelOf = func(context.Context, pgx.Tx) (line.Channel, error) {
			return line.Channel{}, errors.New("database unavailable")
		}
		if available(t, c) {
			t.Error("lineAvailable = true when the channel cannot be read")
		}
		if !strings.Contains(logs.String(), "database unavailable") {
			t.Errorf("no log of the error: %s", logs)
		}
	})
}
