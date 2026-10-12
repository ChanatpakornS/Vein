package httpapi

import (
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-61: a person downloads their data; someone who manages people exports
// it for them, and erases it once they are deactivated.
func TestAC61APersonsDataIsExportedAndErasedOverTheAPI(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	ann := s.addPerson(t, "N0001", "Ann", s.ward.ID)
	annC := s.signedIn(t, ann)
	t.Run("AC-61/a person downloads their own data", func(t *testing.T) {
		got := decodeBody[pdpa.Data](t, annC.mustDo(http.MethodGet, "/api/v1/my-data", nil, http.StatusOK))
		if got.Person.ID != ann.ID || got.Person.Name != "Ann" || !got.Person.HasPassword || len(got.Units) != 1 {
			t.Errorf("data = %+v", got)
		}
	})
	t.Run("AC-61/an admin exports it, and the export is audited", func(t *testing.T) {
		got := decodeBody[pdpa.Data](t, s.admin.mustDo(http.MethodGet, "/api/v1/people/"+ann.ID+"/data", nil, http.StatusOK))
		if got.Person.ID != ann.ID {
			t.Errorf("data = %+v", got.Person)
		}
		if len(s.events(t, "person.data_exported")) != 1 {
			t.Errorf("person.data_exported events = %d, want 1", len(s.events(t, "person.data_exported")))
		}
	})
	t.Run("AC-61/a person's own data is not another's to export", func(t *testing.T) {
		expectError(t, annC.do(http.MethodGet, "/api/v1/people/"+s.adminID+"/data", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-61/an active person is not erased", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/"+ann.ID+"/erase", nil), http.StatusConflict, "person_active")
	})
	s.admin.mustDo(http.MethodPut, "/api/v1/people/"+ann.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
	t.Run("AC-61/once deactivated, she is erased", func(t *testing.T) {
		got := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/"+ann.ID+"/erase", nil, http.StatusOK))
		if !got.Erased || got.Active || got.Name != pdpa.ErasedName || got.StaffID == "N0001" {
			t.Errorf("person = %+v", got)
		}
		events := s.events(t, "person.erased")
		if len(events) != 1 {
			t.Fatalf("person.erased events = %d, want 1", len(events))
		}
	})
	t.Run("AC-61/an erased person is not reactivated", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPut, "/api/v1/people/"+ann.ID+"/active", map[string]bool{"active": true}),
			http.StatusConflict, "person_erased")
	})
	t.Run("AC-61/she stays signed out", func(t *testing.T) {
		expectError(t, annC.do(http.MethodGet, "/api/v1/my-data", nil), http.StatusUnauthorized, "no_session")
	})
}

// AC-06 and AC-61: exporting or erasing a person's data needs cover of every
// role they hold, read from their assignments while they are inactive, as
// they then hold no permission.
func TestAC06AnInactiveOrgAdminsDataNeedsCoverToExportOrErase(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	dora := s.addPerson(t, "D0001", "Dora", s.ward.ID)
	s.assign(t, dora.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	s.admin.mustDo(http.MethodPut, "/api/v1/people/"+dora.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
	t.Run("AC-06/a ward admin does not erase her", func(t *testing.T) {
		expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/people/"+dora.ID+"/erase", nil), http.StatusForbidden, "forbidden")
		if n := len(s.events(t, "person.erased")); n != 0 {
			t.Errorf("person.erased events = %d, want 0", n)
		}
	})
	t.Run("AC-06/a ward admin does not export her data", func(t *testing.T) {
		expectError(t, s.wardAdmin.do(http.MethodGet, "/api/v1/people/"+dora.ID+"/data", nil), http.StatusForbidden, "forbidden")
		if n := len(s.events(t, "person.data_exported")); n != 0 {
			t.Errorf("person.data_exported events = %d, want 0", n)
		}
	})
	t.Run("AC-61/an Org Admin erases her", func(t *testing.T) {
		got := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/"+dora.ID+"/erase", nil, http.StatusOK))
		if !got.Erased {
			t.Errorf("person = %+v", got)
		}
	})
}
