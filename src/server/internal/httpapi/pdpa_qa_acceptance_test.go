package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-61: export and erasure over the API, at their boundaries: who may ask,
// another organisation's person, an erasure asked twice, what the people
// list shows, and no secret in a download.
func TestAC61ExportAndErasureBoundariesOverTheAPI(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	ann := s.addPerson(t, "N"+randomHex(t, 3), "Ann", s.ward.ID)
	annC := s.signedIn(t, ann)
	ron := s.addPerson(t, "R"+randomHex(t, 3), "Ron", s.org.RootUnitID)
	stranger := other.addPerson(t, "O"+randomHex(t, 3), "Olga", other.ward.ID)

	t.Run("AC-61/a download holds no password hash, code or session", func(t *testing.T) {
		body := string(annC.mustDo(http.MethodGet, "/api/v1/my-data", nil, http.StatusOK))
		var secrets []string
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			rows, err := tx.Query(context.Background(), `
				SELECT x FROM (
					SELECT password_hash AS x FROM credentials WHERE person_id = $1
					UNION ALL SELECT code_hash FROM credentials WHERE person_id = $1
					UNION ALL SELECT id::text FROM sessions WHERE person_id = $1
					UNION ALL SELECT encode(token_hash, 'hex') FROM sessions WHERE person_id = $1
					UNION ALL SELECT encode(token_hash, 'base64') FROM sessions WHERE person_id = $1) v WHERE x IS NOT NULL`, ann.ID)
			if err != nil {
				return err
			}
			secrets, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
		if len(secrets) == 0 {
			t.Fatal("Ann has no password hash or session to look for")
		}
		for _, k := range []string{"argon2", "passwordHash", "password_hash", "codeHash", "token"} {
			if strings.Contains(body, k) {
				t.Errorf("download contains %q: %s", k, body)
			}
		}
		for _, sec := range secrets {
			if len(sec) > 20 && strings.Contains(body, sec[:20]) {
				t.Errorf("download contains a secret of Ann's")
			}
		}
	})
	t.Run("AC-61/another organisation's person is not found, to export or erase", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodGet, "/api/v1/people/"+stranger.ID+"/data", nil), http.StatusNotFound, "not_found")
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/"+stranger.ID+"/erase", nil), http.StatusNotFound, "not_found")
		if n := len(s.events(t, "person.data_exported")); n != 0 {
			t.Errorf("person.data_exported events = %d, want 0", n)
		}
	})
	t.Run("AC-61/only people.manage at the home unit erases or exports", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, "/api/v1/people/"+ron.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
		// The ward admin holds people.manage at Surgery; Ron's home is the root.
		expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/people/"+ron.ID+"/erase", nil), http.StatusForbidden, "forbidden")
		expectError(t, s.wardAdmin.do(http.MethodGet, "/api/v1/people/"+ron.ID+"/data", nil), http.StatusForbidden, "forbidden")
		for _, c := range []*client{s.approver, s.staff, s.nobody, annC} {
			expectError(t, c.do(http.MethodPost, "/api/v1/people/"+ron.ID+"/erase", nil), http.StatusForbidden, "forbidden")
		}
		if n := len(s.events(t, "person.erased")); n != 0 {
			t.Errorf("person.erased events = %d, want 0", n)
		}
	})
	t.Run("AC-61/a ward admin erases a deactivated person of their subtree", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, "/api/v1/people/"+ann.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
		got := decodeBody[personListBody](t, s.wardAdmin.mustDo(http.MethodPost, "/api/v1/people/"+ann.ID+"/erase", nil, http.StatusOK))
		if !got.Erased || got.Name != pdpa.ErasedName {
			t.Errorf("person = %+v", got)
		}
	})
	t.Run("AC-61/erasing again answers the same and records nothing more", func(t *testing.T) {
		got := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/"+ann.ID+"/erase", nil, http.StatusOK))
		if !got.Erased || got.Name != pdpa.ErasedName {
			t.Errorf("person = %+v", got)
		}
		if n := len(s.events(t, "person.erased")); n != 1 {
			t.Errorf("person.erased events = %d, want 1", n)
		}
	})
	t.Run("AC-61/the people list says who is erased", func(t *testing.T) {
		list := decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People
		seen := 0
		for _, p := range list {
			if p.ID == ann.ID {
				seen++
				if !p.Erased || p.Active || p.Name != pdpa.ErasedName {
					t.Errorf("Ann in the list = %+v", p)
				}
			} else if p.Erased {
				t.Errorf("%s (%s) listed as erased", p.Name, p.ID)
			}
		}
		if seen != 1 {
			t.Errorf("Ann listed %d times, want once", seen)
		}
	})
	t.Run("AC-61/the erased person's export keeps no name but the audit log's", func(t *testing.T) {
		got := decodeBody[pdpa.Data](t, s.admin.mustDo(http.MethodGet, "/api/v1/people/"+ann.ID+"/data", nil, http.StatusOK))
		if got.Person.Name != pdpa.ErasedName || got.Person.ErasedAt == nil || got.Person.DeactivatedAt == nil ||
			got.Person.HasPassword || got.LINE != nil || got.Digest != nil || len(got.Roles) != 0 || len(got.Notices) != 0 {
			t.Errorf("export after erasure = %+v", got)
		}
		events := s.events(t, "person.erased")
		if len(events) != 1 || events[0].TargetLabel != "Ann" {
			t.Errorf("person.erased events = %+v, want one labelled Ann", events)
		}
	})
	t.Run("AC-61/another organisation's people are untouched", func(t *testing.T) {
		list := decodeBody[peopleBody](t, other.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People
		for _, p := range list {
			if p.Erased || p.Name == pdpa.ErasedName {
				t.Errorf("%+v erased in the other organisation", p)
			}
		}
	})
}
