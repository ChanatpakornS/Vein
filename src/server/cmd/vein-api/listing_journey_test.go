package main

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// journeyVein is a shift as the listing views give it, as far as the
// journey reads it.
type journeyVein struct {
	ID       string `json:"id"`
	UnitID   string `json:"unitId"`
	Date     string `json:"date"`
	StartsAt string `json:"startsAt"`
	EndsAt   string `json:"endsAt"`
	Status   string `json:"status"`
	Holder   *struct {
		Name string `json:"name"`
	} `json:"holder"`
}

// journeyVeins is a listing view's shifts.
type journeyVeins struct {
	TimeZone string        `json:"timeZone"`
	Shifts   []journeyVein `json:"shifts"`
}

// journeyNotices is a person's in-app notices, as far as the journey reads
// them.
type journeyNotices struct {
	Unread  int `json:"unread"`
	Notices []struct {
		ID     string `json:"id"`
		Kind   string `json:"kind"`
		Read   bool   `json:"read"`
		Roster struct {
			UnitName string `json:"unitName"`
			Month    string `json:"month"`
		} `json:"roster"`
	} `json:"notices"`
}

// AC-10 and AC-18 to AC-21, end to end: a nurse whose ward's roster is
// published gets the notice in the app, sees her next shifts, a day of her
// ward, and one shift with its history, through the real vein-api server
// and database; she is told LINE can be linked once the hospital connects
// it. Vitest checks the screens that send these calls.
//
// The subtests are one ordered sequence, each building on the ones before:
// never run them filtered with -run. The sequence stops at the first that
// fails, which reports the failure itself.
func TestAC18AStaffMemberBrowsesTheirPublishedShifts(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "lst-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Listing Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if code == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	addr, _, _ := startServe(t, envOf(env))
	newBrowser := func() *browser {
		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
		t.Cleanup(b.client.CloseIdleConnections)
		return b
	}
	admin, rosa, malee, suda := newBrowser(), newBrowser(), newBrowser(), newBrowser()
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code[1])
	// The month after now in Bangkok, the new organisation's zone, so no
	// date is fixed.
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	month := roster.MonthAt(time.Now(), loc).Next()
	// step runs one subtest of the sequence, pointing every browser at its
	// t, unless an earlier one failed.
	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			admin.t, rosa.t, malee.t, suda.t = t, t, t, t
			f(t)
		})
	}
	session := func(b *browser) map[string]any {
		_, raw := b.expect(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
		return decodeAs[map[string]any](b.t, raw)
	}
	week := "/api/v1/my-shifts?from=" + month.Date(1) + "&to=" + month.Date(7)

	var wardID, rosterPath string
	people := map[string]string{}
	step("AC-01/AC-05/the Org Admin sets up a ward, its shift types and its staff", func(t *testing.T) {
		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		root := decodeAs[[]struct {
			ID string `json:"id"`
		}](t, raw)[0]
		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
		wardID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		rosterPath = "/api/v1/units/" + wardID + "/rosters/" + month.String()
		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
		trackID := decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		for _, st := range []map[string]any{
			{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID},
			{"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#1e3a8a", "trackId": trackID},
		} {
			admin.expect(http.MethodPost, "/api/v1/shift-types", st, http.StatusCreated)
		}
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			people[p.StaffID] = p.ID
		}
		admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": wardID,
			"role": map[string]string{"builtin": "roster_manager"}}, http.StatusCreated)
		for _, who := range []struct {
			b       *browser
			staffID string
		}{{rosa, "R001"}, {malee, "N001"}, {suda, "N002"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
	})

	step("AC-10/the session says LINE cannot be linked until the hospital connects it", func(t *testing.T) {
		if s := session(malee); s["lineLinked"] != false || s["lineAvailable"] != false {
			t.Fatalf("Malee's session = %v, want LINE neither linked nor available", s)
		}
		admin.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "1234567890",
			"loginChannelSecret": "0123456789abcdef0123456789abcdef", "messagingAccessToken": "abcdefghijklmnopqrstuvwxyz"}, http.StatusOK)
		if s := session(malee); s["lineLinked"] != false || s["lineAvailable"] != true {
			t.Errorf("Malee's session = %v, want LINE available and not linked", s)
		}
	})

	shiftID := map[string]string{}
	step("AC-18/the Roster Manager rosters and moves shifts; a Draft lists nothing to staff", func(t *testing.T) {
		for _, s := range []struct {
			name, staffID, code string
			day                 int
		}{
			{"malee morning", "N001", "ช", 1}, {"malee night", "N001", "ด", 2}, {"suda morning", "N002", "ช", 2},
		} {
			_, raw := rosa.expect(http.MethodPost, rosterPath+"/shifts", map[string]string{"date": month.Date(s.day),
				"shiftTypeId": typeOf(t, rosa, s.code), "holderId": people[s.staffID]}, http.StatusCreated)
			shiftID[s.name] = decodeAs[struct {
				ID string `json:"id"`
			}](t, raw).ID
		}
		rosa.expect(http.MethodPut, "/api/v1/shifts/"+shiftID["malee morning"], map[string]string{"date": month.Date(3),
			"shiftTypeId": typeOf(t, rosa, "ช"), "holderId": people["N001"]}, http.StatusOK)
		_, raw := malee.expect(http.MethodGet, week, nil, http.StatusOK)
		if got := decodeAs[journeyVeins](t, raw); len(got.Shifts) != 0 {
			t.Errorf("Malee's shifts of a Draft = %s, want none", raw)
		}
		_, raw = malee.expect(http.MethodGet, "/api/v1/unit-shifts?date="+month.Date(2), nil, http.StatusOK)
		if got := decodeAs[journeyVeins](t, raw); len(got.Shifts) != 0 {
			t.Errorf("Ward 5's Draft day to Malee = %s, want none", raw)
		}
		malee.expect(http.MethodGet, "/api/v1/shifts/"+shiftID["malee night"], nil, http.StatusNotFound)
		// The Roster Manager sees the Draft's shift she manages.
		rosa.expect(http.MethodGet, "/api/v1/shifts/"+shiftID["malee night"], nil, http.StatusOK)
	})

	step("AC-10/the Roster Manager publishes, and the nurse's notices list the unread first", func(t *testing.T) {
		publish := func(path string) {
			_, raw := rosa.expect(http.MethodGet, path, nil, http.StatusOK)
			draft := decodeAs[journeyRoster](t, raw)
			rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
		}
		publish(rosterPath)
		_, raw := malee.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		n := decodeAs[journeyNotices](t, raw)
		if n.Unread != 1 || len(n.Notices) != 1 || n.Notices[0].Kind != "roster.published" || n.Notices[0].Read ||
			n.Notices[0].Roster.Month != month.String() {
			t.Fatalf("Malee's notices = %s, want the published roster, unread", raw)
		}
		first := n.Notices[0].ID
		// The month after is published too, and Malee reads that newer
		// notice: the older one, still unread, stays on top.
		later := month.Next()
		laterPath := "/api/v1/units/" + wardID + "/rosters/" + later.String()
		rosa.expect(http.MethodPost, laterPath+"/shifts", map[string]string{"date": later.Date(1),
			"shiftTypeId": typeOf(t, rosa, "ช"), "holderId": people["N002"]}, http.StatusCreated)
		publish(laterPath)
		_, raw = malee.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		n = decodeAs[journeyNotices](t, raw)
		if n.Unread != 2 || len(n.Notices) != 2 || n.Notices[0].Roster.Month != later.String() {
			t.Fatalf("Malee's notices = %s, want both unread, the newer first", raw)
		}
		malee.expect(http.MethodPost, "/api/v1/notifications/read", map[string][]string{"ids": {n.Notices[0].ID}}, http.StatusNoContent)
		_, raw = malee.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		n = decodeAs[journeyNotices](t, raw)
		if n.Unread != 1 || len(n.Notices) != 2 || n.Notices[0].ID != first || n.Notices[0].Read || !n.Notices[1].Read ||
			n.Notices[1].Roster.Month != later.String() {
			t.Errorf("Malee's notices = %s, want %s's unread notice first, then %s's read one", raw, month, later)
		}
		if s := session(malee); s["lineLinked"] != false || s["lineAvailable"] != true {
			t.Errorf("Malee's session = %v, want her still asked to link LINE", s)
		}
	})

	step("AC-18/the nurse's own shifts of a week, by start, in the hospital's time", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, week, nil, http.StatusOK)
		got := decodeAs[journeyVeins](t, raw)
		if got.TimeZone != "Asia/Bangkok" || len(got.Shifts) != 2 || got.Shifts[0].ID != shiftID["malee night"] ||
			got.Shifts[1].ID != shiftID["malee morning"] {
			t.Fatalf("Malee's week = %s, want her night of the 2nd, then her morning of the 3rd", raw)
		}
		night := got.Shifts[0]
		if night.StartsAt != month.Date(2)+"T20:00:00+07:00" || night.EndsAt != month.Date(3)+"T08:00:00+07:00" ||
			night.Status != "rostered" || night.UnitID != wardID || night.Holder == nil || night.Holder.Name != "Malee" {
			t.Errorf("night = %+v, want 20:00 to 08:00 Bangkok time, rostered, Malee's, in Ward 5", night)
		}
	})

	step("AC-19/the nurse's calendar month has her shifts on their days, and only hers", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/my-shifts?from="+month.Date(1)+"&to="+month.Date(month.Days()), nil, http.StatusOK)
		got := decodeAs[journeyVeins](t, raw)
		if len(got.Shifts) != 2 || got.Shifts[0].Date != month.Date(2) || got.Shifts[1].Date != month.Date(3) {
			t.Errorf("Malee's month = %s, want her night on the 2nd and her morning on the 3rd", raw)
		}
		malee.expect(http.MethodGet, "/api/v1/my-shifts?from="+month.Date(7)+"&to="+month.Date(1), nil, http.StatusUnprocessableEntity)
	})

	step("AC-20/a day of the nurse's ward, by start, with its holders", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/unit-shifts?date="+month.Date(2), nil, http.StatusOK)
		got := decodeAs[journeyVeins](t, raw)
		if len(got.Shifts) != 2 || got.Shifts[0].ID != shiftID["suda morning"] || got.Shifts[0].Holder == nil ||
			got.Shifts[0].Holder.Name != "Suda" || got.Shifts[0].Status != "rostered" || got.Shifts[1].ID != shiftID["malee night"] {
			t.Errorf("Ward 5 on the 2nd = %s, want Suda's morning, then Malee's night", raw)
		}
	})

	step("AC-21/one shift, with its history, to any member of its ward", func(t *testing.T) {
		_, raw := suda.expect(http.MethodGet, "/api/v1/shifts/"+shiftID["malee morning"], nil, http.StatusOK)
		got := decodeAs[struct {
			journeyVein
			RosterStatus string `json:"rosterStatus"`
			History      []struct {
				Action  string `json:"action"`
				Actor   string `json:"actor"`
				Changes []struct {
					Field string `json:"field"`
					From  string `json:"from"`
					To    string `json:"to"`
				} `json:"changes"`
			} `json:"history"`
		}](t, raw)
		if got.Date != month.Date(3) || got.Holder == nil || got.Holder.Name != "Malee" || got.RosterStatus != "published" ||
			got.StartsAt != month.Date(3)+"T08:00:00+07:00" {
			t.Errorf("the shift = %s, want Malee's published morning of the 3rd", raw)
		}
		h := got.History
		if len(h) != 3 || h[0].Action != "shift.created" || h[1].Action != "shift.updated" || h[2].Action != "roster.published" ||
			h[0].Actor != "Rosa" || h[1].Actor != "Rosa" || h[2].Actor != "Rosa" || len(h[1].Changes) != 1 ||
			h[1].Changes[0].From != month.Date(1) || h[1].Changes[0].To != month.Date(3) {
			t.Errorf("history = %+v, want Rosa's adding, moving from the 1st to the 3rd, and publishing", h)
		}
		malee.expect(http.MethodGet, "/api/v1/shifts/"+wardID, nil, http.StatusNotFound)
	})
}
