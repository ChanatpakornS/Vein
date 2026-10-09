package main

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qaShift is a roster shift as the QA journey reads it.
type qaShift struct {
	ID        string `json:"id"`
	Date      string `json:"date"`
	HolderID  string `json:"holderId"`
	MinRankID string `json:"minRankId"`
	StartsAt  string `json:"startsAt"`
	EndsAt    string `json:"endsAt"`
	Traded    bool   `json:"traded"`
}

// qaImport is an import's answer as the QA journey reads it.
type qaImport struct {
	Applied         bool      `json:"applied"`
	Status          string    `json:"status"`
	Revision        int       `json:"revision"`
	ConflictCount   int       `json:"conflictCount"`
	Conflicts       []qaShift `json:"conflicts"`
	PlanFingerprint string    `json:"planFingerprint"`
	Problems        []struct {
		Line int    `json:"line"`
		Code string `json:"code"`
	} `json:"problems"`
}

// qaRoster is a unit's roster as the QA journey reads it.
type qaRoster struct {
	ID       string    `json:"id"`
	Status   string    `json:"status"`
	Revision int       `json:"revision"`
	Shifts   []qaShift `json:"shifts"`
}

// AC-13, AC-15 and AC-16 through the real vein-api server and database,
// for the boundaries the main roster journey does not reach: overlapping
// shifts and a person who is not a member of the unit in a file, the
// minimum rank and track of imported and hand-made shifts against the
// holder's own rank, and a re-import that names a traded shift's slot with
// another code. The month is the one after now in Bangkok. Trading itself
// is Plan 8: the trade is written straight to the test database, as the
// main journey does.
func TestAC13AC15AC16QARosterJourneyBoundaries(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "rqa-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "QA Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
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
	admin, rosa := newBrowser(), newBrowser()
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code[1])
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	month := roster.MonthAt(time.Now(), loc).Next()
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatal(err)
	}

	// Setup: Ward 5 and Ward 6, a Nursing track of PN and RN, three shift
	// types of which the afternoon overlaps the morning, Malee (RN) and
	// Suda (PN) of Ward 5, Wan (RN) of Ward 6, and Rosa (RN) the Roster
	// Manager of Ward 5.
	_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
	root := decodeAs[[]struct {
		ID string `json:"id"`
	}](t, raw)[0]
	_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
	wardID := decodeAs[struct {
		ID string `json:"id"`
	}](t, raw).ID
	admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 6"}, http.StatusCreated)
	rosterPath := "/api/v1/units/" + wardID + "/rosters/" + month.String()
	_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
	nursing := decodeAs[struct {
		ID    string `json:"id"`
		Ranks []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"ranks"`
	}](t, raw)
	rank := map[string]string{}
	for _, r := range nursing.Ranks {
		rank[r.Name] = r.ID
	}
	if rank["PN"] == "" || rank["RN"] == "" {
		t.Fatalf("track = %s, want ranks PN and RN", raw)
	}
	for _, st := range []map[string]any{
		{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": nursing.ID},
		{"code": "บ", "label": "Afternoon", "start": "12:00", "lengthMinutes": 480, "colour": "#ff8c00", "trackId": nursing.ID},
		{"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#1e3a8a", "trackId": nursing.ID},
	} {
		admin.expect(http.MethodPost, "/api/v1/shift-types", st, http.StatusCreated)
	}
	staff := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
		[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"}, []any{"W001", "Wan", "Nursing", "RN", "Ward 6"})
	admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": staff}, http.StatusOK)
	_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
	people := map[string]string{}
	for _, p := range decodeAs[[]struct {
		ID      string `json:"id"`
		StaffID string `json:"staffId"`
	}](t, raw) {
		people[p.StaffID] = p.ID
	}
	if len(people) < 4 {
		t.Fatalf("people = %s, want Malee, Suda, Rosa and Wan", raw)
	}
	admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": wardID,
		"role": map[string]string{"builtin": "roster_manager"}}, http.StatusCreated)
	_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people["R001"]+"/invite", nil, http.StatusCreated)
	signIn(rosa, "R001", decodeAs[struct {
		Code string `json:"code"`
	}](t, raw).Code)

	// trackOf returns the track the database stored for shift id.
	trackOf := func(t *testing.T, id string) string {
		t.Helper()
		var got string
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT track_id::text FROM shifts WHERE id = $1`, id).Scan(&got)
		})
		return got
	}
	getRoster := func(t *testing.T) qaRoster {
		t.Helper()
		rosa.t = t
		_, raw := rosa.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		return decodeAs[qaRoster](t, raw)
	}

	// Line 2 is Malee: a morning and an overlapping afternoon on day 1.
	// Line 3 is Wan, of Ward 6. Line 4 is Suda: a morning on day 1.
	file := rosterXLSX(t, month, map[string]map[int]string{
		"N001": {1: "ช บ"},
		"W001": {1: "ช"},
		"N002": {1: "ช"},
	}, "N001", "W001", "N002")

	ok := t.Run("AC-13/overlapping shifts and a person not a member of the unit are reported, the valid content saved as a Draft", func(t *testing.T) {
		rosa.t = t
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": file, "apply": false, "revision": 0}, http.StatusOK)
		preview := decodeAs[qaImport](t, raw)
		var overlap, notMember bool
		for _, p := range preview.Problems {
			overlap = overlap || p.Code == "shift_overlap" && p.Line == 2
			notMember = notMember || p.Code == "not_member" && p.Line == 3
		}
		if !overlap || !notMember {
			t.Errorf("preview = %s, want shift_overlap on line 2 and not_member on line 3", raw)
		}
		_, raw = rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": file, "apply": true, "revision": 0,
			"planFingerprint": preview.PlanFingerprint}, http.StatusOK)
		if got := decodeAs[qaImport](t, raw); !got.Applied || got.Status != "draft" {
			t.Fatalf("import = %s, want it applied as a Draft", raw)
		}
		r := getRoster(t)
		var suda, wan int
		var malee []qaShift
		for _, s := range r.Shifts {
			switch s.HolderID {
			case people["N002"]:
				suda++
			case people["W001"]:
				wan++
			case people["N001"]:
				malee = append(malee, s)
			}
		}
		if r.Status != "draft" || suda != 1 || wan != 0 {
			t.Errorf("roster = %+v, want a Draft with Suda's morning and nothing of Wan", r)
		}
		for i := range malee {
			for j := i + 1; j < len(malee); j++ {
				a, b := malee[i], malee[j]
				if a.StartsAt < b.EndsAt && b.StartsAt < a.EndsAt {
					t.Errorf("Malee's saved shifts %+v and %+v overlap", a, b)
				}
			}
		}
	})
	if !ok {
		return
	}

	ok = t.Run("AC-15/an imported shift's minimum rank is its holder's rank, and its track the type's", func(t *testing.T) {
		for _, s := range getRoster(t).Shifts {
			want := map[string]string{people["N001"]: rank["RN"], people["N002"]: rank["PN"]}[s.HolderID]
			if s.MinRankID != want {
				t.Errorf("shift %+v: minRankId = %q, want the holder's rank %q", s, s.MinRankID, want)
			}
			if got := trackOf(t, s.ID); got != nursing.ID {
				t.Errorf("shift %s: track = %q, want the type's %q", s.ID, got, nursing.ID)
			}
		}
	})
	if !ok {
		return
	}

	var sudaMorning5 string
	ok = t.Run("AC-15/a shift made by hand takes its holder's rank unless one is given", func(t *testing.T) {
		rosa.t = t
		mornings := typeOf(t, rosa, "ช")
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/shifts", map[string]string{"date": month.Date(5), "shiftTypeId": mornings,
			"holderId": people["N002"]}, http.StatusCreated)
		s := decodeAs[qaShift](t, raw)
		if s.MinRankID != rank["PN"] {
			t.Errorf("Suda's shift = %s, want her rank PN as its minimum", raw)
		}
		if got := trackOf(t, s.ID); got != nursing.ID {
			t.Errorf("Suda's shift track = %q, want %q", got, nursing.ID)
		}
		sudaMorning5 = s.ID
		_, raw = rosa.expect(http.MethodPost, rosterPath+"/shifts", map[string]string{"date": month.Date(6), "shiftTypeId": mornings,
			"holderId": people["N002"], "minRankId": rank["RN"]}, http.StatusCreated)
		if s := decodeAs[qaShift](t, raw); s.MinRankID != rank["RN"] {
			t.Errorf("Suda's shift with RN given = %s, want RN kept", raw)
		}
	})
	if !ok {
		return
	}

	t.Run("AC-16/a re-import that gives a traded shift's slot another code leaves the traded shift as it is and flags it", func(t *testing.T) {
		rosa.t = t
		r := getRoster(t)
		_, raw := rosa.expect(http.MethodPost, "/api/v1/rosters/"+r.ID+"/publish", map[string]int{"revision": r.Revision}, http.StatusOK)
		if got := decodeAs[map[string]any](t, raw); got["status"] != "published" {
			t.Fatalf("publish = %s", raw)
		}
		// A trade (Plan 8) gives Suda's morning on day 5 to Malee.
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE shifts SET holder_id = $1, traded_at = now() WHERE id = $2`, people["N001"], sudaMorning5)
			return err
		})
		var before qaShift
		for _, s := range getRoster(t).Shifts {
			if s.ID == sudaMorning5 {
				before = s
			}
		}
		if !before.Traded || before.HolderID != people["N001"] {
			t.Fatalf("traded shift = %+v, want it traded to Malee", before)
		}
		// The file keeps the rest and names Suda's day 5 as a night.
		again := rosterXLSX(t, month, map[string]map[int]string{
			"N001": {1: "ช"},
			"N002": {1: "ช", 5: "ด", 6: "ช"},
		}, "N001", "N002")
		_, raw = rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": again, "apply": false, "revision": 0}, http.StatusOK)
		preview := decodeAs[qaImport](t, raw)
		flagged := false
		for _, c := range preview.Conflicts {
			flagged = flagged || c.ID == sudaMorning5
		}
		if preview.Applied || preview.Status != "published" || preview.ConflictCount < 1 || !flagged {
			t.Errorf("preview = %s, want the traded morning flagged as a conflict", raw)
		}
		_, raw = rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": again, "apply": true, "revision": preview.Revision,
			"planFingerprint": preview.PlanFingerprint}, http.StatusOK)
		if got := decodeAs[qaImport](t, raw); !got.Applied {
			t.Fatalf("import = %s", raw)
		}
		var after qaShift
		for _, s := range getRoster(t).Shifts {
			if s.ID == sudaMorning5 {
				after = s
			}
		}
		if after != before {
			t.Errorf("traded shift after the re-import = %+v, want it unchanged, %+v", after, before)
		}
	})
}
