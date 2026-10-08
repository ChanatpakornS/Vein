package httpapi

// QA acceptance tests for VEIN-030 (define shift types): the API part of
// AC-04, with the scope (AC-06), isolation (AC-58) and audit (AC-50) rules
// every write follows. Every request goes over a real TCP connection to an
// httptest.Server (see wire in vein029_acceptance_test.go).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// stBody is a shift type request body; an empty unit leaves unitId out.
func stBody(code, label, start string, length int, colour, trackID, unitID string) map[string]any {
	b := map[string]any{"code": code, "label": label, "start": start, "lengthMinutes": length, "colour": colour, "trackId": trackID}
	if unitID != "" {
		b["unitId"] = unitID
	}
	return b
}

// shiftTypes reads the shift types over w.
func (w *wire) shiftTypes() []shiftTypeBody {
	w.t.Helper()
	return decodeBody[[]shiftTypeBody](w.t, w.must(http.MethodGet, "/api/v1/shift-types", nil, http.StatusOK))
}

// createST creates a shift type over w and returns it.
func (w *wire) createST(body map[string]any) shiftTypeBody {
	w.t.Helper()
	return decodeBody[shiftTypeBody](w.t, w.must(http.MethodPost, "/api/v1/shift-types", body, http.StatusCreated))
}

// typesUnchanged runs refuse, then fails the test if the organisation's
// audit log or shift types changed.
func typesUnchanged(t *testing.T, s staffed, read *wire, refuse func()) {
	t.Helper()
	events, types := s.auditCount(t), fmt.Sprint(read.shiftTypes())
	refuse()
	if n := s.auditCount(t); n != events {
		t.Errorf("a refused write recorded %d audit events", n-events)
	}
	if got := fmt.Sprint(read.shiftTypes()); got != types {
		t.Errorf("a refused write changed the shift types:\n  before %s\n  after  %s", types, got)
	}
}

// typeIn returns the type with id from types, failing the test without one.
func typeIn(t *testing.T, types []shiftTypeBody, id string) shiftTypeBody {
	t.Helper()
	for _, st := range types {
		if st.ID == id {
			return st
		}
	}
	t.Fatalf("shift type %s not in %+v", id, types)
	return shiftTypeBody{}
}

// AC-04: an Org Admin defines shift types with code, label, start time,
// length, colour, track and an optional unit over the API, changes them,
// and any member lists them; a type may cross midnight; codes and colours
// follow their rules, and a refused write changes nothing.
func TestAC04ShiftTypesOverHTTP(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)
	staff := overWire(t, s.orgFixture, s.staff)
	tr2 := decodeBody[trackBody](t, admin.must(http.MethodPost, "/api/v1/tracks",
		map[string]any{"name": "Pharmacy", "ranks": []string{"Pharmacist"}}, http.StatusCreated))

	var morning, wardMorning, night, pharmacy shiftTypeBody
	t.Run("AC-04/an organisation-wide type, colour stored in lower case", func(t *testing.T) {
		raw := admin.must(http.MethodPost, "/api/v1/shift-types", stBody("ช", "Morning", "07:00", 480, "#FFD700", s.track.ID, ""), http.StatusCreated)
		morning = decodeBody[shiftTypeBody](t, raw)
		want := shiftTypeBody{ID: morning.ID, Code: "ช", Label: "Morning", Start: "07:00", LengthMinutes: 480, Colour: "#ffd700", TrackID: s.track.ID}
		if morning.ID == "" || morning != want {
			t.Errorf("created %+v, want %+v", morning, want)
		}
		if strings.Contains(string(raw), "unitId") {
			t.Errorf("an organisation-wide type shows a unitId: %s", raw)
		}
	})
	t.Run("AC-04/a type of a unit beside the organisation's with the same code", func(t *testing.T) {
		wardMorning = admin.createST(stBody("ช", "Morning (5A)", "06:30", 480, "#ffd700", s.track.ID, s.ward.ID))
		if wardMorning.UnitID != s.ward.ID || wardMorning.Start != "06:30" {
			t.Errorf("ward type = %+v", wardMorning)
		}
	})
	t.Run("AC-04/a type crosses midnight", func(t *testing.T) {
		night = admin.createST(stBody("ด", "Night", "20:00", 720, "#000080", s.track.ID, ""))
		if night.Start != "20:00" || night.LengthMinutes != 720 {
			t.Errorf("night = %+v", night)
		}
		long := admin.createST(stBody("ยาว", "Day and night", "23:59", 1440, "#123abc", s.track.ID, ""))
		if long.Start != "23:59" || long.LengthMinutes != 1440 {
			t.Errorf("a 24-hour type from 23:59 = %+v", long)
		}
		short := admin.createST(stBody("สั้น", "Minute", "00:00", 1, "#000000", s.track.ID, ""))
		if short.Start != "00:00" || short.LengthMinutes != 1 {
			t.Errorf("a one-minute type from 00:00 = %+v", short)
		}
		testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
			for id, crosses := range map[string]bool{night.ID: true, long.ID: true, short.ID: false, morning.ID: false} {
				got, err := shifttype.Get(context.Background(), tx, id)
				if err != nil {
					return err
				}
				if got.CrossesMidnight() != crosses {
					t.Errorf("%s %s CrossesMidnight = %v, want %v", got.Code, got.Label, got.CrossesMidnight(), crosses)
				}
			}
			return nil
		})
	})
	t.Run("AC-04/the same code on another track", func(t *testing.T) {
		pharmacy = admin.createST(stBody("ช", "Pharmacy morning", "08:00", 480, "#00ff00", tr2.ID, ""))
	})
	t.Run("AC-04/a code is trimmed and may have 16 Thai characters", func(t *testing.T) {
		trimmed := admin.createST(stBody("  บ\t", "Evening", "15:00", 480, "#ff8800", s.track.ID, ""))
		if trimmed.Code != "บ" {
			t.Errorf("code = %q, want บ", trimmed.Code)
		}
		long := admin.createST(stBody(strings.Repeat("ก", 16), "Long code", "09:00", 60, "#ff8800", s.track.ID, ""))
		if long.Code != strings.Repeat("ก", 16) {
			t.Errorf("code = %q", long.Code)
		}
	})
	t.Run("AC-04/codes differing only in case are two codes", func(t *testing.T) {
		admin.createST(stBody("n", "n", "09:00", 60, "#ff8800", s.track.ID, ""))
		admin.createST(stBody("N", "N", "09:00", 60, "#ff8800", s.track.ID, ""))
	})

	t.Run("AC-04/every member lists every type", func(t *testing.T) {
		for _, c := range []*client{s.staff, s.nobody, s.approver, s.admin} {
			types := overWire(t, s.orgFixture, c).shiftTypes()
			if len(types) != 10 {
				t.Errorf("listed %d types, want 10: %+v", len(types), types)
			}
			if got := typeIn(t, types, morning.ID); got != morning {
				t.Errorf("listed %+v, want %+v", got, morning)
			}
			if got := typeIn(t, types, wardMorning.ID); got != wardMorning {
				t.Errorf("listed %+v, want %+v", got, wardMorning)
			}
		}
	})

	t.Run("AC-04/a change sets every field", func(t *testing.T) {
		changed := decodeBody[shiftTypeBody](t, admin.must(http.MethodPut, "/api/v1/shift-types/"+night.ID,
			stBody("ดก", "Late night", "22:30", 600, "#ABCDEF", tr2.ID, s.surgery.ID), http.StatusOK))
		want := shiftTypeBody{ID: night.ID, Code: "ดก", Label: "Late night", Start: "22:30", LengthMinutes: 600, Colour: "#abcdef",
			TrackID: tr2.ID, UnitID: s.surgery.ID}
		if changed != want {
			t.Errorf("changed = %+v, want %+v", changed, want)
		}
		if got := typeIn(t, staff.shiftTypes(), night.ID); got != want {
			t.Errorf("listed after the change %+v, want %+v", got, want)
		}
		back := decodeBody[shiftTypeBody](t, admin.must(http.MethodPut, "/api/v1/shift-types/"+night.ID,
			stBody("ด", "Night", "20:00", 720, "#000080", s.track.ID, ""), http.StatusOK))
		if back.UnitID != "" || back.TrackID != s.track.ID {
			t.Errorf("made organisation-wide again = %+v", back)
		}
	})
	t.Run("AC-04/an id in the body does not choose the type changed", func(t *testing.T) {
		b := stBody("ช", "Morning", "07:15", 480, "#ffd700", s.track.ID, "")
		b["id"] = pharmacy.ID
		got := decodeBody[shiftTypeBody](t, admin.must(http.MethodPut, "/api/v1/shift-types/"+morning.ID, b, http.StatusOK))
		if got.ID != morning.ID || got.Start != "07:15" {
			t.Errorf("changed %+v, want %s at 07:15", got, morning.ID)
		}
		if p := typeIn(t, staff.shiftTypes(), pharmacy.ID); p != pharmacy {
			t.Errorf("the type named in the body changed: %+v", p)
		}
	})

	unknown := "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"
	for _, c := range []struct {
		name         string
		method, path string
		body         any
		status       int
		code         string
	}{
		{"AC-04/an empty code", http.MethodPost, "", stBody("", "X", "07:00", 60, "#ffd700", s.track.ID, ""), 422, "shift_code_invalid"},
		{"AC-04/a code of spaces", http.MethodPost, "", stBody("   ", "X", "07:00", 60, "#ffd700", s.track.ID, ""), 422, "shift_code_invalid"},
		{"AC-04/a code of two words", http.MethodPost, "", stBody("a b", "X", "07:00", 60, "#ffd700", s.track.ID, ""), 422, "shift_code_invalid"},
		{"AC-04/a code of 17 characters", http.MethodPost, "", stBody(strings.Repeat("ก", 17), "X", "07:00", 60, "#ffd700", s.track.ID, ""), 422, "shift_code_invalid"},
		{"AC-04/a code of a zero-width space", http.MethodPost, "", stBody("​", "X", "07:00", 60, "#ffd700", s.track.ID, ""), 422, "shift_code_invalid"},
		{"AC-04/a code with a soft hyphen", http.MethodPost, "", stBody("A­B", "X", "07:00", 60, "#ffd700", s.track.ID, ""), 422, "shift_code_invalid"},
		{"AC-04/an empty label", http.MethodPost, "", stBody("X", "", "07:00", 60, "#ffd700", s.track.ID, ""), 422, "name_required"},
		{"AC-04/a start of 24:00", http.MethodPost, "", stBody("X", "X", "24:00", 60, "#ffd700", s.track.ID, ""), 422, "shift_start_invalid"},
		{"AC-04/a start of 7:00", http.MethodPost, "", stBody("X", "X", "7:00", 60, "#ffd700", s.track.ID, ""), 422, "shift_start_invalid"},
		{"AC-04/a start of 07:60", http.MethodPost, "", stBody("X", "X", "07:60", 60, "#ffd700", s.track.ID, ""), 422, "shift_start_invalid"},
		{"AC-04/no start", http.MethodPost, "", stBody("X", "X", "", 60, "#ffd700", s.track.ID, ""), 422, "shift_start_invalid"},
		{"AC-04/no length", http.MethodPost, "", stBody("X", "X", "07:00", 0, "#ffd700", s.track.ID, ""), 422, "shift_length_invalid"},
		{"AC-04/a negative length", http.MethodPost, "", stBody("X", "X", "07:00", -60, "#ffd700", s.track.ID, ""), 422, "shift_length_invalid"},
		{"AC-04/a length of 1441 minutes", http.MethodPost, "", stBody("X", "X", "07:00", 1441, "#ffd700", s.track.ID, ""), 422, "shift_length_invalid"},
		{"AC-04/a colour of three digits", http.MethodPost, "", stBody("X", "X", "07:00", 60, "#fff", s.track.ID, ""), 422, "colour_invalid"},
		{"AC-04/a colour without #", http.MethodPost, "", stBody("X", "X", "07:00", 60, "ffd700", s.track.ID, ""), 422, "colour_invalid"},
		{"AC-04/a colour of seven digits", http.MethodPost, "", stBody("X", "X", "07:00", 60, "#ffd7000", s.track.ID, ""), 422, "colour_invalid"},
		{"AC-04/a colour not hex", http.MethodPost, "", stBody("X", "X", "07:00", 60, "#gggggg", s.track.ID, ""), 422, "colour_invalid"},
		{"AC-04/a colour by name", http.MethodPost, "", stBody("X", "X", "07:00", 60, "gold", s.track.ID, ""), 422, "colour_invalid"},
		{"AC-04/no colour", http.MethodPost, "", stBody("X", "X", "07:00", 60, "", s.track.ID, ""), 422, "colour_invalid"},
		{"AC-04/a colour with a newline", http.MethodPost, "", stBody("X", "X", "07:00", 60, "#ffd700\n", s.track.ID, ""), 422, "colour_invalid"},
		{"AC-04/an unknown track", http.MethodPost, "", stBody("X", "X", "07:00", 60, "#ffd700", unknown, ""), 404, "not_found"},
		{"AC-04/an unknown unit", http.MethodPost, "", stBody("X", "X", "07:00", 60, "#ffd700", s.track.ID, unknown), 404, "not_found"},
		{"AC-04/a malformed unit", http.MethodPost, "", stBody("X", "X", "07:00", 60, "#ffd700", s.track.ID, "not-a-unit"), 404, "not_found"},
		{"AC-04/an unknown field", http.MethodPost, "", map[string]any{"code": "X", "label": "X", "start": "07:00", "lengthMinutes": 60,
			"colour": "#ffd700", "trackId": s.track.ID, "endsAt": "15:00"}, 400, "bad_request"},
		{"AC-04/a second organisation-wide ช of the track", http.MethodPost, "", stBody("ช", "Again", "08:00", 60, "#ffd700", s.track.ID, ""), 409, "shift_code_taken"},
		{"AC-04/a second ช of the track at Ward 5A", http.MethodPost, "", stBody("ช", "Again", "08:00", 60, "#ffd700", s.track.ID, s.ward.ID), 409, "shift_code_taken"},
		{"AC-04/a change to a code the track has", http.MethodPut, night.ID, stBody("ช", "Night", "20:00", 720, "#000080", s.track.ID, ""), 409, "shift_code_taken"},
		{"AC-04/a move onto a unit whose type has the code", http.MethodPut, morning.ID, stBody("ช", "Morning", "07:00", 480, "#ffd700", s.track.ID, s.ward.ID), 409, "shift_code_taken"},
		{"AC-04/a change with a bad colour", http.MethodPut, night.ID, stBody("ด", "Night", "20:00", 720, "navy", s.track.ID, ""), 422, "colour_invalid"},
		{"AC-04/a change with a bad start", http.MethodPut, night.ID, stBody("ด", "Night", "8pm", 720, "#000080", s.track.ID, ""), 422, "shift_start_invalid"},
		{"AC-04/a change to an unknown track", http.MethodPut, night.ID, stBody("ด", "Night", "20:00", 720, "#000080", unknown, ""), 404, "not_found"},
		{"AC-04/a change of an unknown type", http.MethodPut, unknown, stBody("ด", "Night", "20:00", 720, "#000080", s.track.ID, ""), 404, "not_found"},
		{"AC-04/a change of a malformed id", http.MethodPut, "not-an-id", stBody("ด", "Night", "20:00", 720, "#000080", s.track.ID, ""), 404, "not_found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := "/api/v1/shift-types"
			if c.method == http.MethodPut {
				path += "/" + c.path
			}
			typesUnchanged(t, s, staff, func() { admin.refused(c.method, path, c.body, c.status, c.code) })
		})
	}
	t.Run("AC-04/a long code's refusal names the limit", func(t *testing.T) {
		_, b := admin.do(http.MethodPost, "/api/v1/shift-types", stBody(strings.Repeat("A", 17), "X", "07:00", 60, "#ffd700", s.track.ID, ""))
		var e errorBody
		if err := json.Unmarshal(b, &e); err != nil || fmt.Sprint(e.Error.Params["max"]) != "16" {
			t.Errorf("refusal = %s, want params.max 16", b)
		}
	})
}

// AC-04: the roster import's Match resolves a code at a unit, for a track,
// to the nearest unit-specific type at or above the unit, else to the
// organisation-wide one, over the types and tree the API stored.
func TestAC04MatchResolvesACodeAtAUnitFromTheAPIsTypes(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)
	medicine := decodeBody[unitBody](t, admin.must(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.org.RootUnitID, "name": "Medicine"}, http.StatusCreated))
	team := decodeBody[unitBody](t, admin.must(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
	tr2 := decodeBody[trackBody](t, admin.must(http.MethodPost, "/api/v1/tracks",
		map[string]any{"name": "Pharmacy", "ranks": []string{"Pharmacist"}}, http.StatusCreated))

	orgWide := admin.createST(stBody("ช", "Morning", "07:00", 480, "#ffd700", s.track.ID, ""))
	surgery := admin.createST(stBody("ช", "Morning (Surgery)", "07:30", 480, "#ffd700", s.track.ID, s.surgery.ID))
	ward := admin.createST(stBody("ช", "Morning (5A)", "06:30", 480, "#ffd700", s.track.ID, s.ward.ID))
	atRoot := admin.createST(stBody("บ", "Evening (root)", "15:00", 480, "#ff8800", s.track.ID, s.org.RootUnitID))
	admin.createST(stBody("บ", "Evening", "15:30", 480, "#ff8800", s.track.ID, ""))
	pharmacy := admin.createST(stBody("ช", "Pharmacy morning", "08:00", 480, "#00ff00", tr2.ID, ""))
	night := admin.createST(stBody("ด", "Night", "20:00", 720, "#000080", s.track.ID, medicine.ID))

	match := func(t *testing.T, code, trackID, unitID string) (shifttype.Type, bool) {
		t.Helper()
		var got shifttype.Type
		var ok bool
		testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
			ctx := context.Background()
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			types, err := shifttype.List(ctx, tx)
			if err != nil {
				return err
			}
			got, ok, err = shifttype.Match(tree, types, code, trackID, unitID)
			if err != nil {
				t.Errorf("Match(%s, %s): %v", code, unitID, err)
			}
			return nil
		})
		return got, ok
	}
	check := func(t *testing.T, cases []struct{ name, code, track, unit, want string }) {
		t.Helper()
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				got, ok := match(t, c.code, c.track, c.unit)
				if ok != (c.want != "") || got.ID != c.want {
					t.Errorf("Match(%s, %s) = %q %v, want %q", c.code, c.unit, got.ID, ok, c.want)
				}
			})
		}
	}
	check(t, []struct{ name, code, track, unit, want string }{
		{"AC-04/at Ward 5A its own type", "ช", s.track.ID, s.ward.ID, ward.ID},
		{"AC-04/below Ward 5A the ward's type", "ช", s.track.ID, team.ID, ward.ID},
		{"AC-04/at Surgery the surgery's type", "ช", s.track.ID, s.surgery.ID, surgery.ID},
		{"AC-04/at Medicine the organisation's type", "ช", s.track.ID, medicine.ID, orgWide.ID},
		{"AC-04/at the root the organisation's type", "ช", s.track.ID, s.org.RootUnitID, orgWide.ID},
		{"AC-04/a type of the root beats the organisation's", "บ", s.track.ID, s.ward.ID, atRoot.ID},
		{"AC-04/another track's code is its own", "ช", tr2.ID, s.ward.ID, pharmacy.ID},
		{"AC-04/a unit's type does not apply outside it", "ด", s.track.ID, s.ward.ID, ""},
		{"AC-04/a unit's type applies in it, crossing midnight", "ด", s.track.ID, medicine.ID, night.ID},
		{"AC-04/an unknown code", "x", s.track.ID, s.ward.ID, ""},
	})

	// Move Ward 5A under Medicine, and Surgery's type to Medicine.
	admin.must(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]string{"parentId": medicine.ID}, http.StatusOK)
	admin.must(http.MethodPut, "/api/v1/shift-types/"+surgery.ID,
		stBody("ช", "Morning (Medicine)", "07:30", 480, "#ffd700", s.track.ID, medicine.ID), http.StatusOK)
	admin.must(http.MethodPut, "/api/v1/shift-types/"+ward.ID,
		stBody("ช", "Morning (Team)", "06:30", 480, "#ffd700", s.track.ID, team.ID), http.StatusOK)
	check(t, []struct{ name, code, track, unit, want string }{
		{"AC-04/after the moves Ward 5A takes Medicine's type", "ช", s.track.ID, s.ward.ID, surgery.ID},
		{"AC-04/after the moves the team keeps its type", "ช", s.track.ID, team.ID, ward.ID},
		{"AC-04/after the moves Surgery takes the organisation's", "ช", s.track.ID, s.surgery.ID, orgWide.ID},
		{"AC-04/after the moves Ward 5A is inside Medicine's night", "ด", s.track.ID, s.ward.ID, night.ID},
	})
}

// AC-06: a shift-type write needs org.manage where the type applies now and
// where it will apply, the root for an organisation-wide one; a refused
// write changes nothing.
func TestAC06ShiftTypeWritesNeedOrgManageWhereTheyApply(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)
	staff := overWire(t, s.orgFixture, s.staff)
	medicine := decodeBody[unitBody](t, admin.must(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.org.RootUnitID, "name": "Medicine"}, http.StatusCreated))
	ed := s.addPerson(t, "E0001", "Surgery editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Shift editor", rbac.ManageOrg)})
	editor := overWire(t, s.orgFixture, s.signedIn(t, ed))

	orgWide := admin.createST(stBody("ช", "Morning", "07:00", 480, "#ffd700", s.track.ID, ""))
	medType := admin.createST(stBody("ช", "Morning (Medicine)", "07:00", 480, "#ffd700", s.track.ID, medicine.ID))
	wardType := editor.createST(stBody("ช", "Morning (5A)", "06:30", 480, "#ffd700", s.track.ID, s.ward.ID))

	put := func(id string) string { return "/api/v1/shift-types/" + id }
	for _, c := range []struct {
		name         string
		who          *wire
		method, path string
		body         any
	}{
		{"AC-06/add an organisation-wide type below the root", editor, http.MethodPost, "/api/v1/shift-types", stBody("บ", "E", "15:00", 480, "#ff8800", s.track.ID, "")},
		{"AC-06/add a type at the root below it", editor, http.MethodPost, "/api/v1/shift-types", stBody("บ", "E", "15:00", 480, "#ff8800", s.track.ID, s.org.RootUnitID)},
		{"AC-06/add a type at a unit outside the scope", editor, http.MethodPost, "/api/v1/shift-types", stBody("บ", "E", "15:00", 480, "#ff8800", s.track.ID, medicine.ID)},
		{"AC-06/change an organisation-wide type", editor, http.MethodPut, put(orgWide.ID), stBody("ช", "Mine", "07:00", 480, "#ffd700", s.track.ID, "")},
		{"AC-06/move an organisation-wide type into the scope", editor, http.MethodPut, put(orgWide.ID), stBody("ฉ", "Mine", "07:00", 480, "#ffd700", s.track.ID, s.surgery.ID)},
		{"AC-06/move a type outside the scope into it", editor, http.MethodPut, put(medType.ID), stBody("ฉ", "Mine", "07:00", 480, "#ffd700", s.track.ID, s.surgery.ID)},
		{"AC-06/change a type outside the scope in place", editor, http.MethodPut, put(medType.ID), stBody("ช", "Mine", "07:00", 480, "#ffd700", s.track.ID, medicine.ID)},
		{"AC-06/move a type in the scope out of it", editor, http.MethodPut, put(wardType.ID), stBody("ฉ", "Gone", "06:30", 480, "#ffd700", s.track.ID, medicine.ID)},
		{"AC-06/make a type in the scope organisation-wide", editor, http.MethodPut, put(wardType.ID), stBody("ฉ", "Gone", "06:30", 480, "#ffd700", s.track.ID, "")},
		{"AC-06/move a type in the scope to the root", editor, http.MethodPut, put(wardType.ID), stBody("ฉ", "Gone", "06:30", 480, "#ffd700", s.track.ID, s.org.RootUnitID)},
		{"AC-06/other permissions are not org.manage", overWire(t, s.orgFixture, s.wardAdmin), http.MethodPost, "/api/v1/shift-types", stBody("บ", "E", "15:00", 480, "#ff8800", s.track.ID, s.ward.ID)},
		{"AC-06/staff cannot add a type", staff, http.MethodPost, "/api/v1/shift-types", stBody("บ", "E", "15:00", 480, "#ff8800", s.track.ID, s.ward.ID)},
		{"AC-06/staff cannot change a type", staff, http.MethodPut, put(wardType.ID), stBody("ช", "Mine", "06:30", 480, "#ffd700", s.track.ID, s.ward.ID)},
		{"AC-06/an approver cannot change a type", overWire(t, s.orgFixture, s.approver), http.MethodPut, put(wardType.ID), stBody("ช", "Mine", "06:30", 480, "#ffd700", s.track.ID, s.ward.ID)},
		{"AC-06/no role cannot add a type", overWire(t, s.orgFixture, s.nobody), http.MethodPost, "/api/v1/shift-types", stBody("บ", "E", "15:00", 480, "#ff8800", s.track.ID, s.ward.ID)},
	} {
		t.Run(c.name, func(t *testing.T) {
			typesUnchanged(t, s, staff, func() { c.who.refused(c.method, c.path, c.body, http.StatusForbidden, "forbidden") })
		})
	}

	t.Run("AC-06/org.manage at a unit covers its subtree", func(t *testing.T) {
		moved := decodeBody[shiftTypeBody](t, editor.must(http.MethodPut, put(wardType.ID),
			stBody("ช", "Morning (Surgery)", "06:45", 480, "#ffd700", s.track.ID, s.surgery.ID), http.StatusOK))
		if moved.UnitID != s.surgery.ID || moved.Start != "06:45" {
			t.Errorf("moved = %+v", moved)
		}
		editor.createST(stBody("บ", "Evening (5A)", "15:00", 480, "#ff8800", s.track.ID, s.ward.ID))
	})

	t.Run("AC-06/every member reads the types", func(t *testing.T) {
		for _, c := range []*client{s.staff, s.nobody, s.approver, s.wardAdmin} {
			if got := overWire(t, s.orgFixture, c).shiftTypes(); len(got) != 4 {
				t.Errorf("a member lists %d types, want 4", len(got))
			}
		}
	})

	t.Run("AC-06/anyone not signed in reads and writes nothing", func(t *testing.T) {
		anon := overWire(t, s.orgFixture, nil)
		anon.refused(http.MethodGet, "/api/v1/shift-types", nil, http.StatusUnauthorized, "no_session")
		typesUnchanged(t, s, staff, func() {
			anon.refused(http.MethodPost, "/api/v1/shift-types", stBody("บ", "E", "15:00", 480, "#ff8800", s.track.ID, ""), http.StatusUnauthorized, "no_session")
			anon.refused(http.MethodPut, put(orgWide.ID), stBody("ช", "E", "15:00", 480, "#ff8800", s.track.ID, ""), http.StatusUnauthorized, "no_session")
		})
	})
}

// AC-58: another organisation's shift types, tracks and units read as
// missing to any caller, and are never listed or changed.
func TestAC58AnotherOrganisationsShiftTypesAreNotFoundOverHTTP(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	otherAdmin := overWire(t, other.orgFixture, other.admin)
	theirs := otherAdmin.createST(stBody("ช", "Secret", "07:00", 480, "#ffd700", other.track.ID, ""))
	theirWard := otherAdmin.createST(stBody("ช", "Secret 5A", "07:00", 480, "#ffd700", other.track.ID, other.ward.ID))
	admin := overWire(t, s.orgFixture, s.admin)
	staff := overWire(t, s.orgFixture, s.staff)
	mine := admin.createST(stBody("ช", "Morning", "07:00", 480, "#ffd700", s.track.ID, ""))
	otherBefore, otherEvents := fmt.Sprint(otherAdmin.shiftTypes()), other.auditCount(t)

	t.Run("AC-58/the list holds only the organisation's own", func(t *testing.T) {
		for _, w := range []*wire{admin, staff} {
			got := w.shiftTypes()
			if len(got) != 1 || got[0].ID != mine.ID {
				t.Errorf("listed %+v, want only %s", got, mine.ID)
			}
		}
	})

	body := func(trackID, unitID string) map[string]any {
		return stBody("ช", "Mine", "07:00", 480, "#ffd700", trackID, unitID)
	}
	for _, c := range []struct {
		name         string
		who          *wire
		method, path string
		body         any
	}{
		{"AC-58/admin changes their organisation-wide type", admin, http.MethodPut, "/api/v1/shift-types/" + theirs.ID, body(s.track.ID, "")},
		{"AC-58/admin changes their unit's type", admin, http.MethodPut, "/api/v1/shift-types/" + theirWard.ID, body(s.track.ID, s.ward.ID)},
		{"AC-58/admin changes their type with their track", admin, http.MethodPut, "/api/v1/shift-types/" + theirs.ID, body(other.track.ID, "")},
		{"AC-58/staff changes their type", staff, http.MethodPut, "/api/v1/shift-types/" + theirs.ID, body(s.track.ID, "")},
		{"AC-58/admin adds a type of their track", admin, http.MethodPost, "/api/v1/shift-types", stBody("บ", "Mine", "07:00", 480, "#ffd700", other.track.ID, "")},
		{"AC-58/admin adds a type at their unit", admin, http.MethodPost, "/api/v1/shift-types", stBody("บ", "Mine", "07:00", 480, "#ffd700", s.track.ID, other.ward.ID)},
		{"AC-58/admin adds a type at their root", admin, http.MethodPost, "/api/v1/shift-types", stBody("บ", "Mine", "07:00", 480, "#ffd700", s.track.ID, other.org.RootUnitID)},
		{"AC-58/staff adds a type at their unit", staff, http.MethodPost, "/api/v1/shift-types", stBody("บ", "Mine", "07:00", 480, "#ffd700", s.track.ID, other.ward.ID)},
		{"AC-58/admin gives a type their track", admin, http.MethodPut, "/api/v1/shift-types/" + mine.ID, body(other.track.ID, "")},
		{"AC-58/admin moves a type to their unit", admin, http.MethodPut, "/api/v1/shift-types/" + mine.ID, body(s.track.ID, other.ward.ID)},
	} {
		t.Run(c.name+": not found", func(t *testing.T) {
			typesUnchanged(t, s, staff, func() { c.who.refused(c.method, c.path, c.body, http.StatusNotFound, "not_found") })
		})
	}

	t.Run("AC-58/the other organisation is untouched", func(t *testing.T) {
		if got := fmt.Sprint(otherAdmin.shiftTypes()); got != otherBefore {
			t.Errorf("their types changed:\n  before %s\n  after  %s", otherBefore, got)
		}
		if n := other.auditCount(t); n != otherEvents {
			t.Errorf("the other organisation has %d new audit events", n-otherEvents)
		}
	})
}

// AC-04 (AC-50): each shift-type write records one audit event by the
// caller, with the type's fields as flat camelCase values before and after;
// a refused write records none.
func TestAC04ShiftTypeChangesAreAuditedFlat(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)

	start := s.auditCount(t)
	wide := admin.createST(stBody("ช", "Morning", "07:00", 480, "#FFD700", s.track.ID, ""))
	ward := admin.createST(stBody("ด", "Night", "20:00", 720, "#000080", s.track.ID, s.ward.ID))
	admin.must(http.MethodPut, "/api/v1/shift-types/"+ward.ID,
		stBody("ดก", "Late night", "22:00", 600, "#000081", s.track.ID, s.surgery.ID), http.StatusOK)
	admin.refused(http.MethodPost, "/api/v1/shift-types", stBody("ช", "Again", "07:00", 480, "#ffd700", s.track.ID, ""), http.StatusConflict, "shift_code_taken")
	admin.refused(http.MethodPut, "/api/v1/shift-types/"+wide.ID, stBody("ช", "Morning", "07:00", 480, "red", s.track.ID, ""), 422, "colour_invalid")
	if n := s.auditCount(t) - start; n != 3 {
		t.Errorf("3 writes and 2 refusals recorded %d audit events, want 3", n)
	}

	created, updated := s.events(t, "shift_type.created"), s.events(t, "shift_type.updated")
	for _, e := range append(append([]auditEvent{}, created...), updated...) {
		if e.ActorPersonID != s.adminID || e.TargetType != "shift_type" {
			t.Errorf("%s by %q of %q, want the admin's, of shift_type", e.Action, e.ActorPersonID, e.TargetType)
		}
		for _, m := range []map[string]string{e.Before, e.After} {
			for k := range m {
				if !camelCaseKey.MatchString(k) {
					t.Errorf("%s has value key %q, want camelCase", e.Action, k)
				}
			}
		}
	}
	values := func(code, label, start, length, colour, unit string) map[string]string {
		return map[string]string{"code": code, "label": label, "start": start, "lengthMinutes": length, "colour": colour,
			"trackId": s.track.ID, "unitId": unit}
	}

	t.Run("AC-04/an added type records its values after", func(t *testing.T) {
		if len(created) != 2 {
			t.Fatalf("shift_type.created = %+v", created)
		}
		for i, c := range []struct {
			id, label string
			after     map[string]string
		}{
			{wide.ID, "ช Morning", values("ช", "Morning", "07:00", "480", "#ffd700", "")},
			{ward.ID, "ด Night", values("ด", "Night", "20:00", "720", "#000080", s.ward.ID)},
		} {
			e := created[i]
			if e.TargetID != c.id || e.TargetLabel != c.label || e.Before != nil || fmt.Sprint(e.After) != fmt.Sprint(c.after) {
				t.Errorf("shift_type.created = %+v, want %s %q after %v", e, c.id, c.label, c.after)
			}
		}
		if created[1].ScopeUnitID != s.ward.ID {
			t.Errorf("a ward type's event is scoped to %q, want Ward 5A", created[1].ScopeUnitID)
		}
		t.Logf("an organisation-wide type's event has scope %q (root %s)", created[0].ScopeUnitID, s.org.RootUnitID)
	})

	t.Run("AC-04/a change records the values before and after", func(t *testing.T) {
		if len(updated) != 1 {
			t.Fatalf("shift_type.updated = %+v", updated)
		}
		e := updated[0]
		before := values("ด", "Night", "20:00", "720", "#000080", s.ward.ID)
		after := values("ดก", "Late night", "22:00", "600", "#000081", s.surgery.ID)
		if e.TargetID != ward.ID || e.TargetLabel != "ดก Late night" || fmt.Sprint(e.Before) != fmt.Sprint(before) || fmt.Sprint(e.After) != fmt.Sprint(after) {
			t.Errorf("shift_type.updated = %+v, want before %v after %v", e, before, after)
		}
	})
}

// AC-04: the shift types the API returns carry exactly the fields
// openapi.json documents for ShiftType, with every required one present,
// and unitId only for a unit's type.
func TestAC04ShiftTypeResponsesMatchTheContract(t *testing.T) {
	raw, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string                   `json:"required"`
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	sc, ok := doc.Components.Schemas["ShiftType"]
	if !ok {
		t.Fatal("openapi.json has no ShiftType schema")
	}
	check := func(t *testing.T, obj map[string]json.RawMessage, unit bool) {
		t.Helper()
		for k := range obj {
			if _, ok := sc.Properties[k]; !ok {
				t.Errorf("ShiftType has field %q the contract does not document", k)
			}
		}
		for _, k := range append([]string{"id"}, sc.Required...) {
			if _, ok := obj[k]; !ok {
				t.Errorf("ShiftType lacks field %q: %v", k, obj)
			}
		}
		if _, has := obj["unitId"]; has != unit {
			t.Errorf("ShiftType %v: unitId present = %v, want %v", obj, has, unit)
		}
	}

	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	admin := overWire(t, s.orgFixture, s.admin)
	wide := decodeBody[map[string]json.RawMessage](t, admin.must(http.MethodPost, "/api/v1/shift-types",
		stBody("ช", "Morning", "07:00", 480, "#ffd700", s.track.ID, ""), http.StatusCreated))
	check(t, wide, false)
	ward := decodeBody[map[string]json.RawMessage](t, admin.must(http.MethodPost, "/api/v1/shift-types",
		stBody("ช", "Morning", "07:00", 480, "#ffd700", s.track.ID, s.ward.ID), http.StatusCreated))
	check(t, ward, true)
	var id string
	_ = json.Unmarshal(ward["id"], &id)
	check(t, decodeBody[map[string]json.RawMessage](t, admin.must(http.MethodPut, "/api/v1/shift-types/"+id,
		stBody("ช", "Morning", "07:00", 480, "#ffd700", s.track.ID, s.surgery.ID), http.StatusOK)), true)
	for _, st := range decodeBody[[]map[string]json.RawMessage](t, admin.must(http.MethodGet, "/api/v1/shift-types", nil, http.StatusOK)) {
		var uid string
		_ = json.Unmarshal(st["unitId"], &uid)
		check(t, st, uid != "")
	}
}
