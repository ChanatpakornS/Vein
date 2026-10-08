package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// fakeLINE stands in for LINE Login: its consent screen is a URL carrying
// the state, and it confirms a code of the form "code-for-<user ID>".
type fakeLINE struct{}

func (fakeLINE) AuthorizeURL(state, redirectURI string) string {
	return "https://line.test/authorize?" + url.Values{"state": {state}, "redirect_uri": {redirectURI}}.Encode()
}

func (fakeLINE) UserID(_ context.Context, code, _ string) (string, error) {
	if id, ok := strings.CutPrefix(code, "code-for-"); ok {
		return id, nil
	}
	return "", fmt.Errorf("fake LINE: unknown code: %w", line.ErrExchange)
}

// lineUserID returns a LINE user ID made from n.
func lineUserID(n int) string { return fmt.Sprintf("U%032x", n) }

// startLink consents for c and returns the state LINE was given, and the
// redirect URI.
func startLink(t *testing.T, c *client) (state, redirectURI string) {
	t.Helper()
	b := decodeBody[authorizeBody](t, c.mustDo(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK))
	u, err := url.Parse(b.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state"), u.Query().Get("redirect_uri")
}

// comeBack follows LINE's redirect back to the callback with query q, and
// returns where the server sends the browser.
func comeBack(t *testing.T, c *client, q url.Values) string {
	t.Helper()
	resp := c.do(http.MethodGet, "/api/v1/line/callback?"+q.Encode(), nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("callback = %d %s, want 303", resp.StatusCode, readBody(t, resp))
	}
	return resp.Header.Get("Location")
}

func linked(t *testing.T, c *client) bool {
	t.Helper()
	return decodeBody[sessionBody](t, c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)).LineLinked
}

// AC-09: after the first sign-in the person is asked to link LINE, and
// linking requires their explicit consent.
func TestAC09LinkingLINENeedsExplicitConsent(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})

	t.Run("AC-09/after the first sign-in, the session says LINE is not linked, so the app asks", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0001", "Ann", f.ward.ID))
		if linked(t, c) {
			t.Error("lineLinked = true for a new person")
		}
	})
	t.Run("AC-09/without consent nothing starts", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0002", "Bee", f.ward.ID))
		for _, body := range []any{map[string]bool{"consent": false}, map[string]any{}} {
			expectError(t, c.do(http.MethodPost, "/api/v1/line/link", body), http.StatusUnprocessableEntity, "consent_required")
		}
	})
	t.Run("AC-09/with consent, the person goes to LINE and comes back linked, with the consent recorded", func(t *testing.T) {
		cat := f.addPerson(t, "N0003", "Cat", f.ward.ID)
		c := f.signedIn(t, cat)
		consentAt := f.clock.Now()
		state, redirectURI := startLink(t, c)
		if want := "http://" + f.host + "/api/v1/line/callback"; redirectURI != want {
			t.Errorf("redirect URI = %q, want %q", redirectURI, want)
		}
		f.clock.advance(2 * time.Minute)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(3)}, "state": {state}}); got != lineLinked {
			t.Errorf("callback sends the browser to %q, want %q", got, lineLinked)
		}
		if !linked(t, c) {
			t.Error("lineLinked = false after linking")
		}
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var userID string
			var consented, at time.Time
			if err := tx.QueryRow(context.Background(), "SELECT line_user_id, consented_at, linked_at FROM line_links WHERE person_id = $1",
				cat.ID).Scan(&userID, &consented, &at); err != nil {
				return err
			}
			if userID != lineUserID(3) || !consented.Equal(consentAt) || !at.Equal(f.clock.Now()) {
				t.Errorf("link = %s consented %v linked %v; want %s consented %v linked %v", userID, consented, at, lineUserID(3), consentAt, f.clock.Now())
			}
			return nil
		})
	})
	t.Run("AC-09/declining at LINE links nothing", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0004", "Dee", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"error": {"access_denied"}, "state": {state}}); got != lineCancelled {
			t.Errorf("callback sends the browser to %q, want %q", got, lineCancelled)
		}
		if linked(t, c) {
			t.Error("lineLinked = true after declining")
		}
	})
	t.Run("AC-09/a state from another session links nothing", func(t *testing.T) {
		eve := f.signedIn(t, f.addPerson(t, "N0005", "Eve", f.ward.ID))
		fay := f.signedIn(t, f.addPerson(t, "N0006", "Fay", f.ward.ID))
		state, _ := startLink(t, eve)
		if got := comeBack(t, fay, url.Values{"code": {"code-for-" + lineUserID(6)}, "state": {state}}); got != lineFailed {
			t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
		}
		if linked(t, eve) || linked(t, fay) {
			t.Error("someone was linked by another session's state")
		}
	})
	t.Run("AC-09/a code LINE does not confirm links nothing, and the state is used up", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0007", "Gus", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"forged"}, "state": {state}}); got != lineFailed {
			t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
		}
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(7)}, "state": {state}}); got != lineFailed {
			t.Errorf("reusing the state sends the browser to %q, want %q", got, lineFailed)
		}
	})
	t.Run("AC-09/a LINE account linked to another person is refused", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0008", "Hal", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(3)}, "state": {state}}); got != lineTaken {
			t.Errorf("callback sends the browser to %q, want %q", got, lineTaken)
		}
	})
	t.Run("AC-09/the person can unlink", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0009", "Ida", f.ward.ID))
		state, _ := startLink(t, c)
		comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(9)}, "state": {state}})
		c.mustDo(http.MethodDelete, "/api/v1/line/link", nil, http.StatusNoContent)
		if linked(t, c) {
			t.Error("lineLinked = true after unlinking")
		}
	})
	t.Run("AC-09/without a LINE channel, linking is unavailable", func(t *testing.T) {
		g := newOrgFixture(t, pool, nil) // no LINE provider
		c := g.signedIn(t, g.addPerson(t, "N0010", "Jo", g.ward.ID))
		expectError(t, c.do(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}), http.StatusServiceUnavailable, "line_unavailable")
	})
	t.Run("AC-58/a state of another organisation's session links nothing", func(t *testing.T) {
		other := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
		otherClient := other.signedIn(t, other.addPerson(t, "N0011", "Kim", other.ward.ID))
		state, _ := startLink(t, otherClient)
		mine := f.signedIn(t, f.addPerson(t, "N0012", "Lee", f.ward.ID))
		if got := comeBack(t, mine, url.Values{"code": {"code-for-" + lineUserID(12)}, "state": {state}}); got != lineFailed {
			t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
		}
	})
}

// AC-50: linking and unlinking LINE are recorded, by the person, without
// their LINE user ID.
func TestAC50LINELinksAreAudited(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.signedIn(t, ann)
	state, _ := startLink(t, c)
	comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {state}})
	c.mustDo(http.MethodDelete, "/api/v1/line/link", nil, http.StatusNoContent)
	c.mustDo(http.MethodDelete, "/api/v1/line/link", nil, http.StatusNoContent) // nothing left to unlink

	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			"SELECT action || ' by ' || actor_name || ' of ' || target_label || ' ' || coalesce(after::text, '') FROM audit_events ORDER BY occurred_at")
		if err != nil {
			return err
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(got) != 2 || !strings.HasPrefix(got[0], "person.line_linked by Ann of Ann ") || got[1] != "person.line_unlinked by Ann of Ann " {
			t.Errorf("audit events = %q, want one line_linked and one line_unlinked, by Ann", got)
		}
		for _, e := range got {
			if strings.Contains(e, lineUserID(1)) {
				t.Errorf("event %q carries the LINE user ID", e)
			}
		}
		return nil
	})
}
