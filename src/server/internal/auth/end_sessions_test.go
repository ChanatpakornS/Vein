package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: EndSessions ends every session of a person, as deactivating them
// does, so reactivating them later brings none back.
func TestAC05EndSessionsEndsAPersonsSessions(t *testing.T) {
	f := newFixture(t, testdb.New(t), "A0001")
	s, err := f.withCode(t, f.invite(t, t0), t0)
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return auth.EndSessions(context.Background(), tx, f.person.ID)
	})
	if _, err := f.lookup(t, s.Token, t0); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup after EndSessions = %v, want ErrNoSession", err)
	}
}
