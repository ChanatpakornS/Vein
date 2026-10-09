package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// AC-04: an Org Admin defines and changes shift types over the API; any
// member reads them.
func TestAC04AnOrgAdminDefinesShiftTypes(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	night := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/shift-types", map[string]any{
		"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#000080", "trackId": s.track.ID,
	}, http.StatusCreated))
	if night.ID == "" || night.Start != "20:00" || night.LengthMinutes != 720 || night.UnitID != "" {
		t.Errorf("night = %+v", night)
	}
	ward := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/shift-types", map[string]any{
		"code": "ด", "label": "Night (5A)", "start": "21:00", "lengthMinutes": 600, "colour": "#000080", "trackId": s.track.ID,
		"unitId": s.ward.ID,
	}, http.StatusCreated))
	changed := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/shift-types/"+ward.ID, map[string]any{
		"code": "ด", "label": "Night (5A)", "start": "22:00", "lengthMinutes": 600, "colour": "#000080", "trackId": s.track.ID,
		"unitId": s.ward.ID,
	}, http.StatusOK))
	if changed.Start != "22:00" {
		t.Errorf("changed = %+v, want it to start at 22:00", changed)
	}
	types := decodeBody[[]shiftTypeBody](t, s.staff.mustDo(http.MethodGet, "/api/v1/shift-types", nil, http.StatusOK))
	if len(types) != 2 {
		t.Errorf("types = %+v, want 2", types)
	}
	for _, c := range []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{"AC-04/a code once per track and unit", map[string]any{"code": "ด", "label": "Again", "start": "20:00", "lengthMinutes": 60,
			"colour": "#000080", "trackId": s.track.ID}, http.StatusConflict, "shift_code_taken"},
		{"AC-04/a start time is HH:MM", map[string]any{"code": "บ", "label": "Evening", "start": "25:00", "lengthMinutes": 60,
			"colour": "#000080", "trackId": s.track.ID}, http.StatusUnprocessableEntity, "shift_start_invalid"},
		{"AC-04/a shift lasts at most a day", map[string]any{"code": "บ", "label": "Evening", "start": "16:00", "lengthMinutes": 1441,
			"colour": "#000080", "trackId": s.track.ID}, http.StatusUnprocessableEntity, "shift_length_invalid"},
		{"AC-04/a colour is #rrggbb", map[string]any{"code": "บ", "label": "Evening", "start": "16:00", "lengthMinutes": 480,
			"colour": "blue", "trackId": s.track.ID}, http.StatusUnprocessableEntity, "colour_invalid"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, s.admin.do(http.MethodPost, "/api/v1/shift-types", c.body), c.status, c.code)
		})
	}
	t.Run("AC-50/creating and changing a type is audited", func(t *testing.T) {
		created, updated := s.events(t, "shift_type.created"), s.events(t, "shift_type.updated")
		if len(created) != 2 || created[1].After["unitId"] != s.ward.ID || created[0].After["start"] != "20:00" {
			t.Errorf("shift_type.created = %+v", created)
		}
		if len(updated) != 1 || updated[0].Before["start"] != "21:00" || updated[0].After["start"] != "22:00" {
			t.Errorf("shift_type.updated = %+v", updated)
		}
	})
}

// AC-06: org.manage at a unit covers that unit's shift types and no
// organisation-wide one.
func TestAC06ShiftTypesAreManagedWhereTheyApply(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	ed := s.addPerson(t, "E0001", "Editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Unit editor", rbac.ManageOrg)})
	c := s.signedIn(t, ed)
	body := map[string]any{"code": "ช", "label": "Morning", "start": "07:00", "lengthMinutes": 480, "colour": "#ffd700",
		"trackId": s.track.ID, "unitId": s.ward.ID}
	mine := decodeBody[shiftTypeBody](t, c.mustDo(http.MethodPost, "/api/v1/shift-types", body, http.StatusCreated))
	delete(body, "unitId")
	expectError(t, c.do(http.MethodPost, "/api/v1/shift-types", body), http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPut, "/api/v1/shift-types/"+mine.ID, body), http.StatusForbidden, "forbidden")
}

// AC-58: another organisation's shift type, track and unit read as missing.
func TestAC58AnotherOrganisationsShiftTypesAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	theirs := decodeBody[shiftTypeBody](t, other.admin.mustDo(http.MethodPost, "/api/v1/shift-types", map[string]any{
		"code": "ช", "label": "Morning", "start": "07:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": other.track.ID,
	}, http.StatusCreated))
	mine := map[string]any{"code": "ช", "label": "Morning", "start": "07:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": s.track.ID}
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/shift-types/"+theirs.ID, mine), http.StatusNotFound, "not_found")
	mine["trackId"] = other.track.ID
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/shift-types", mine), http.StatusNotFound, "not_found")
	mine["trackId"], mine["unitId"] = s.track.ID, other.ward.ID
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/shift-types", mine), http.StatusNotFound, "not_found")
	if got := decodeBody[[]shiftTypeBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/shift-types", nil, http.StatusOK)); len(got) != 0 {
		t.Errorf("shift types = %+v, want none of the other organisation's", got)
	}
}

// AC-06: a shift-type write is authorised against the tree as it stands once
// the write holds the organisation's lock, so a move another admin commits
// meanwhile cannot carry the type's unit out of the caller's scope.
func TestAC06AShiftTypeWriteIsAuthorisedAgainstTheTreeItWaitedFor(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	medicine := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.org.RootUnitID, "name": "Medicine"}, http.StatusCreated))
	ed := s.addPerson(t, "E0001", "Surgery editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Unit editor", rbac.ManageOrg)})
	editor := s.signedIn(t, ed)
	body := map[string]any{"code": "ช", "label": "Morning", "start": "07:00", "lengthMinutes": 480, "colour": "#ffd700",
		"trackId": s.track.ID, "unitId": s.ward.ID}
	mine := decodeBody[shiftTypeBody](t, editor.mustDo(http.MethodPost, "/api/v1/shift-types", body, http.StatusCreated))
	changed := map[string]any{"code": "ช", "label": "Morning (long)", "start": "07:00", "lengthMinutes": 720, "colour": "#ffd700",
		"trackId": s.track.ID, "unitId": s.ward.ID}
	added := map[string]any{"code": "บ", "label": "Evening", "start": "15:00", "lengthMinutes": 480, "colour": "#ff8800",
		"trackId": s.track.ID, "unitId": s.ward.ID}

	for _, c := range []struct {
		name         string
		method, path string
		body         any
	}{
		{"AC-06/the unit of a new type leaves the scope", http.MethodPost, "/api/v1/shift-types", added},
		{"AC-06/the unit of a changed type leaves the scope", http.MethodPut, "/api/v1/shift-types/" + mine.ID, changed},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			holder := testdb.BeginInOrg(t, s.pool, s.org.ID, pgx.ReadCommitted)
			t.Cleanup(func() {
				_ = holder.Rollback(ctx)
				testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
					return org.MoveUnit(ctx, tx, s.ward.ID, s.surgery.ID)
				})
			})
			if err := org.MoveUnit(ctx, holder, s.ward.ID, medicine.ID); err != nil {
				t.Fatal(err)
			}
			holderPID := testdb.BackendPID(t, holder)
			before := s.auditCount(t)

			done := make(chan *http.Response, 1)
			go func() { done <- editor.do(c.method, c.path, c.body) }()
			waitUntilAnyBlockedBy(t, s.pool, holderPID, done)
			if err := holder.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			expectError(t, <-done, http.StatusForbidden, "forbidden")
			if n := s.auditCount(t); n != before {
				t.Errorf("a refused write recorded %d audit events", n-before)
			}
		})
	}
	types := decodeBody[[]shiftTypeBody](t, s.staff.mustDo(http.MethodGet, "/api/v1/shift-types", nil, http.StatusOK))
	if len(types) != 1 || types[0].Label != "Morning" {
		t.Errorf("types = %+v, want only the first Morning, unchanged", types)
	}
}

// AC-04: a change that changes nothing answers with the type and records no
// audit event, as a unit's does.
func TestAC04AShiftTypeChangeThatChangesNothingRecordsNoEvent(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	body := map[string]any{"code": "ช", "label": "Morning", "start": "07:00", "lengthMinutes": 480, "colour": "#ffd700",
		"trackId": s.track.ID, "unitId": s.ward.ID}
	created := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/shift-types", body, http.StatusCreated))
	before := s.auditCount(t)
	body["code"], body["colour"] = " ช ", "#FFD700" // cleaned to what is stored
	got := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/shift-types/"+created.ID, body, http.StatusOK))
	if got != created {
		t.Errorf("type = %+v, want %+v", got, created)
	}
	if n := s.auditCount(t); n != before {
		t.Errorf("a change of nothing recorded %d audit events", n-before)
	}
}

// AC-04 and AC-15: a shift's track is its type's, so a type that a roster
// uses cannot move to another track; its other fields still change.
func TestAC15AShiftTypeRostersUseKeepsItsTrack(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	body := map[string]any{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700",
		"trackId": s.track.ID}
	morning := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/shift-types", body, http.StatusCreated))
	ann := s.addPerson(t, "N0001", "Ann", s.ward.ID)
	ctx := context.Background()
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		m, err := roster.ParseMonth("2026-11")
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, s.ward.ID, m)
		if err != nil {
			return err
		}
		st, err := shifttype.Get(ctx, tx, morning.ID)
		if err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		loc, err := roster.Location(s.org.TimeZone)
		if err != nil {
			return err
		}
		sh, err := roster.Build(roster.Place{Tree: tree, UnitID: s.ward.ID, Month: m, Loc: loc}, m.Date(2), st, ann, "")
		if err != nil {
			return err
		}
		_, err = roster.Add(ctx, tx, r, []roster.NewShift{sh})
		return err
	})
	var medicine track.Track
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		medicine, err = track.Create(ctx, tx, "Medicine", []string{"Intern"})
		return err
	})
	body["trackId"] = medicine.ID
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/shift-types/"+morning.ID, body), http.StatusConflict, "shift_type_in_use")
	body["trackId"], body["label"] = s.track.ID, "Morning (ward)"
	s.admin.mustDo(http.MethodPut, "/api/v1/shift-types/"+morning.ID, body, http.StatusOK)
}
