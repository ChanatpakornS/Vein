package main

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qaVein is a shift as the listing views give it, with every field AC-20's
// row and AC-21's detail name that Stage 1 has.
type qaVein struct {
	ID          string `json:"id"`
	UnitID      string `json:"unitId"`
	Date        string `json:"date"`
	ShiftTypeID string `json:"shiftTypeId"`
	TrackID     string `json:"trackId"`
	MinRankID   string `json:"minRankId"`
	StartsAt    string `json:"startsAt"`
	EndsAt      string `json:"endsAt"`
	Status      string `json:"status"`
	Holder      *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"holder"`
}

// qaVeins is a listing view's answer.
type qaVeins struct {
	TimeZone string   `json:"timeZone"`
	Shifts   []qaVein `json:"shifts"`
}

// qaVeinDetail is GET /api/v1/shifts/{id}'s answer.
type qaVeinDetail struct {
	qaVein
	RosterStatus string `json:"rosterStatus"`
	TimeZone     string `json:"timeZone"`
	History      []struct {
		At     string `json:"at"`
		Action string `json:"action"`
		Actor  string `json:"actor"`
	} `json:"history"`
}

// AC-18 to AC-21 through the real vein-api server and database, for what
// the main listing journey does not reach: the dashboard's seven days
// counted from today in the hospital's zone (no fixed date), a traded
// shift and a vacancy in the lists, every field of a row and of the
// detail that Stage 1 has (the on-top amount is Plan 8's), a ward the
// nurse is not a member of, and another organisation on the same server.
// Trading is Plan 8: the trade and the vacancy are written straight to the
// test database, as the roster QA journey does.
func TestAC18AC19AC20AC21QAListingJourneyBoundaries(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "lqa-" + randomHexString(t, 5)
	otherSlug := "lqb-" + randomHexString(t, 5)
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	codeRE := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`)
	newOrg := func(name, slug string) string {
		var out bytes.Buffer
		if err := createOrg(ctx, []string{"-name", name, "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
			envOf(env), &out, time.Now()); err != nil {
			t.Fatalf("create-org %s: %v", slug, err)
		}
		code := codeRE.FindStringSubmatch(out.String())
		if code == nil {
			t.Fatalf("create-org printed %q, want a one-time code", out.String())
		}
		return code[1]
	}
	code, otherCode := newOrg("Listing QA Hospital", slug), newOrg("Other Hospital", otherSlug)
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatal(err)
	}
	addr, _, _ := startServe(t, envOf(env))
	newBrowser := func(slug string) *browser {
		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
		t.Cleanup(b.client.CloseIdleConnections)
		return b
	}
	admin, rosa, malee, suda, wan := newBrowser(slug), newBrowser(slug), newBrowser(slug), newBrowser(slug), newBrowser(slug)
	otherAdmin := newBrowser(otherSlug)
	all := []*browser{admin, rosa, malee, suda, wan, otherAdmin}
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code)
	signIn(otherAdmin, "A0001", otherCode)

	// Today in Bangkok, the organisation's zone, and the days after it.
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, loc)
	day := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }

	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			for _, b := range all {
				b.t = t
			}
			f(t)
		})
	}

	var ward5, ward6, trackID, rnID string
	people := map[string]string{}
	types := map[string]string{}
	shift := map[string]string{}
	step("setup/two wards, their staff and a Roster Manager; shifts from today on, published", func(t *testing.T) {
		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		root := decodeAs[[]struct {
			ID string `json:"id"`
		}](t, raw)[0]
		for name, id := range map[string]*string{"Ward 5": &ward5, "Ward 6": &ward6} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": name}, http.StatusCreated)
			*id = decodeAs[struct {
				ID string `json:"id"`
			}](t, raw).ID
		}
		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
		track := decodeAs[struct {
			ID    string `json:"id"`
			Ranks []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"ranks"`
		}](t, raw)
		trackID = track.ID
		for _, r := range track.Ranks {
			if r.Name == "RN" {
				rnID = r.ID
			}
		}
		if rnID == "" {
			t.Fatalf("track = %s, want the rank RN", raw)
		}
		for _, st := range []map[string]any{
			{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID},
			{"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#1e3a8a", "trackId": trackID},
		} {
			admin.expect(http.MethodPost, "/api/v1/shift-types", st, http.StatusCreated)
		}
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
			[]any{"W001", "Wan", "Nursing", "RN", "Ward 6"}, []any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			people[p.StaffID] = p.ID
		}
		for _, unit := range []string{ward5, ward6} {
			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": unit,
				"role": map[string]string{"builtin": "roster_manager"}}, http.StatusCreated)
		}
		for _, who := range []struct {
			b       *browser
			staffID string
		}{{rosa, "R001"}, {malee, "N001"}, {suda, "N002"}, {wan, "W001"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
		types["ช"], types["ด"] = typeOf(t, rosa, "ช"), typeOf(t, rosa, "ด")

		rosters := map[string]bool{}
		for _, s := range []struct {
			name, unit, staffID, code string
			day                       int
		}{
			{"malee morning +1", ward5, "N001", "ช", 1},
			{"suda morning +1", ward5, "N002", "ช", 1},
			{"suda night +1", ward5, "N002", "ด", 1},   // made a vacancy below
			{"suda morning +3", ward5, "N002", "ช", 3}, // traded to Malee below
			{"malee night +6", ward5, "N001", "ด", 6},
			{"malee night +7", ward5, "N001", "ด", 7},
			{"wan morning +1", ward6, "W001", "ช", 1},
		} {
			path := "/api/v1/units/" + s.unit + "/rosters/" + day(s.day)[:7]
			rosters[path] = true
			_, raw := rosa.expect(http.MethodPost, path+"/shifts", map[string]string{"date": day(s.day),
				"shiftTypeId": types[s.code], "holderId": people[s.staffID]}, http.StatusCreated)
			shift[s.name] = decodeAs[struct {
				ID string `json:"id"`
			}](t, raw).ID
		}
		for path := range rosters {
			_, raw := rosa.expect(http.MethodGet, path, nil, http.StatusOK)
			draft := decodeAs[journeyRoster](t, raw)
			rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
		}
		// Plan 8 trades; Stage 1 only shows the outcome.
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE shifts SET holder_id = $2, traded_at = now() WHERE id = $1`, shift["suda morning +3"], people["N001"]); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE shifts SET holder_id = NULL, rostered_holder_id = NULL WHERE id = $1`, shift["suda night +1"])
			return err
		})
	})

	step("AC-18/the dashboard's next seven days from today: the 7th day after today is left out", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/my-shifts?from="+day(0)+"&to="+day(6), nil, http.StatusOK)
		got := decodeAs[qaVeins](t, raw)
		if got.TimeZone != "Asia/Bangkok" || len(got.Shifts) != 3 || got.Shifts[0].ID != shift["malee morning +1"] ||
			got.Shifts[1].ID != shift["suda morning +3"] || got.Shifts[2].ID != shift["malee night +6"] {
			t.Fatalf("Malee's next seven days = %s, want her morning of %s, the traded morning of %s and her night of %s, not %s's",
				raw, day(1), day(3), day(6), day(7))
		}
		if s := got.Shifts[1]; s.Status != "traded" || s.Holder == nil || s.Holder.Name != "Malee" {
			t.Errorf("the shift traded to Malee = %+v, want traded and hers", s)
		}
		if s := got.Shifts[0]; s.Status != "rostered" || s.ShiftTypeID != types["ช"] || s.UnitID != ward5 ||
			s.StartsAt != day(1)+"T08:00:00+07:00" || s.EndsAt != day(1)+"T16:00:00+07:00" {
			t.Errorf("Malee's morning = %+v, want a rostered Ward 5 morning, 08:00 to 16:00 Bangkok time", s)
		}
	})

	step("AC-19/a night is on the calendar day it starts, not the day it ends", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/my-shifts?from="+day(7)+"&to="+day(7), nil, http.StatusOK)
		got := decodeAs[qaVeins](t, raw)
		if len(got.Shifts) != 1 || got.Shifts[0].ID != shift["malee night +7"] || got.Shifts[0].Date != day(7) {
			t.Errorf("Malee's %s = %s, want only her night that starts that day", day(7), raw)
		}
	})

	step("AC-20/a day of the nurse's ward: holders, a vacancy, types, times and status; not another ward's", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/unit-shifts?date="+day(1), nil, http.StatusOK)
		got := decodeAs[qaVeins](t, raw)
		byID := map[string]qaVein{}
		for _, s := range got.Shifts {
			byID[s.ID] = s
			if s.UnitID != ward5 {
				t.Errorf("Ward 5's day lists %+v, of another unit", s)
			}
		}
		if len(got.Shifts) != 3 {
			t.Fatalf("Ward 5 on %s = %s, want Malee's and Suda's mornings and the vacant night", day(1), raw)
		}
		if _, listed := byID[shift["wan morning +1"]]; listed {
			t.Errorf("Ward 5's day lists Wan's Ward 6 shift: %s", raw)
		}
		vacant := byID[shift["suda night +1"]]
		if vacant.Status != "vacancy" || vacant.Holder != nil || vacant.ShiftTypeID != types["ด"] ||
			vacant.StartsAt != day(1)+"T20:00:00+07:00" || vacant.EndsAt != day(2)+"T08:00:00+07:00" {
			t.Errorf("the vacant night = %+v, want no holder, status vacancy, 20:00 to 08:00", vacant)
		}
		if strings.Contains(string(raw), `"holder":null`) {
			t.Errorf("a vacancy's holder is null, want it absent: %s", raw)
		}
		suda := byID[shift["suda morning +1"]]
		if suda.Status != "rostered" || suda.Holder == nil || suda.Holder.Name != "Suda" || suda.ShiftTypeID != types["ช"] {
			t.Errorf("Suda's morning = %+v, want hers, rostered, a morning", suda)
		}
		if got.Shifts[2].ID != shift["suda night +1"] {
			t.Errorf("Ward 5 on %s = %s, want the night last, by start", day(1), raw)
		}
	})

	step("AC-20/a member of another ward sees only that ward's day", func(t *testing.T) {
		_, raw := wan.expect(http.MethodGet, "/api/v1/unit-shifts?date="+day(1), nil, http.StatusOK)
		got := decodeAs[qaVeins](t, raw)
		if len(got.Shifts) != 1 || got.Shifts[0].ID != shift["wan morning +1"] || got.Shifts[0].UnitID != ward6 {
			t.Errorf("Ward 6 on %s to Wan = %s, want Wan's morning only", day(1), raw)
		}
	})

	step("AC-21/the detail has the unit, date, type, times, track, minimum rank, holder, status and dated history", func(t *testing.T) {
		_, raw := suda.expect(http.MethodGet, "/api/v1/shifts/"+shift["malee night +6"], nil, http.StatusOK)
		got := decodeAs[qaVeinDetail](t, raw)
		if got.UnitID != ward5 || got.Date != day(6) || got.ShiftTypeID != types["ด"] || got.TrackID != trackID ||
			got.MinRankID != rnID || got.StartsAt != day(6)+"T20:00:00+07:00" || got.EndsAt != day(7)+"T08:00:00+07:00" ||
			got.Holder == nil || got.Holder.Name != "Malee" || got.Holder.ID != people["N001"] || got.Status != "rostered" ||
			got.RosterStatus != "published" || got.TimeZone != "Asia/Bangkok" {
			t.Errorf("Malee's night = %s, want Ward 5, %s, a night 20:00 to 08:00, Nursing, RN at least, Malee's, rostered, published", raw, day(6))
		}
		if len(got.History) != 2 || got.History[0].Action != "shift.created" || got.History[1].Action != "roster.published" {
			t.Fatalf("history = %+v, want created then published", got.History)
		}
		for _, h := range got.History {
			at, err := time.Parse(time.RFC3339, h.At)
			if err != nil || !strings.HasSuffix(h.At, "+07:00") || h.Actor != "Rosa" || at.After(time.Now().Add(time.Minute)) ||
				at.Before(now.Add(-time.Hour)) {
				t.Errorf("event = %+v, want Rosa's, in Bangkok time, of this run", h)
			}
		}
	})

	step("AC-21/a traded shift says traded, with its new holder, and opens to her", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/shifts/"+shift["suda morning +3"], nil, http.StatusOK)
		got := decodeAs[qaVeinDetail](t, raw)
		if got.Status != "traded" || got.Holder == nil || got.Holder.Name != "Malee" {
			t.Errorf("the traded morning = %s, want traded, Malee's", raw)
		}
	})

	step("AC-21/another ward's shift is not found to the nurse, and hers not to the other ward", func(t *testing.T) {
		malee.expect(http.MethodGet, "/api/v1/shifts/"+shift["wan morning +1"], nil, http.StatusNotFound)
		wan.expect(http.MethodGet, "/api/v1/shifts/"+shift["malee night +6"], nil, http.StatusNotFound)
		wan.expect(http.MethodGet, "/api/v1/shifts/"+shift["wan morning +1"], nil, http.StatusOK)
	})

	step("AC-21/another organisation on the same server finds none of these shifts", func(t *testing.T) {
		for _, id := range []string{shift["malee night +6"], shift["suda night +1"]} {
			otherAdmin.expect(http.MethodGet, "/api/v1/shifts/"+id, nil, http.StatusNotFound)
		}
		_, raw := otherAdmin.expect(http.MethodGet, "/api/v1/unit-shifts?date="+day(1), nil, http.StatusOK)
		if got := decodeAs[qaVeins](t, raw); len(got.Shifts) != 0 {
			t.Errorf("the other hospital's day = %s, want none", raw)
		}
		_, raw = otherAdmin.expect(http.MethodGet, "/api/v1/my-shifts?from="+day(0)+"&to="+day(6), nil, http.StatusOK)
		if got := decodeAs[qaVeins](t, raw); len(got.Shifts) != 0 {
			t.Errorf("the other hospital's admin's week = %s, want none", raw)
		}
		// Malee's session cookie means nothing at the other hospital's host.
		stray := &browser{t: t, addr: addr, host: otherSlug + ".vein.example", client: malee.client, cookie: malee.cookie}
		stray.expect(http.MethodGet, "/api/v1/my-shifts?from="+day(0)+"&to="+day(6), nil, http.StatusUnauthorized)
		stray.expect(http.MethodGet, "/api/v1/shifts/"+shift["malee night +6"], nil, http.StatusUnauthorized)
	})
}
