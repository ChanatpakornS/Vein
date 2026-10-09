package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// rosterXLSX is an .xlsx roster for month m: the header numbering its days
// from C1, then a row per staff ID of order, with its codes by day.
func rosterXLSX(t *testing.T, m roster.Month, rows map[string]map[int]string, order ...string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	header := []any{"Staff ID", "Name"}
	for d := 1; d <= m.Days(); d++ {
		header = append(header, d)
	}
	all := [][]any{header}
	for _, id := range order {
		row := make([]any, 2+m.Days())
		row[0], row[1] = id, id
		for d, codes := range rows[id] {
			row[1+d] = codes
		}
		all = append(all, row)
	}
	for i, r := range all {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// importResult is what a roster import answers, as far as the journey
// reads it.
type importResult struct {
	Applied         bool   `json:"applied"`
	Status          string `json:"status"`
	Revision        int    `json:"revision"`
	AddedCount      int    `json:"addedCount"`
	RemovedCount    int    `json:"removedCount"`
	Kept            int    `json:"kept"`
	ProblemCount    int    `json:"problemCount"`
	ConflictCount   int    `json:"conflictCount"`
	PlanFingerprint string `json:"planFingerprint"`
	Problems        []struct {
		Line int    `json:"line"`
		Code string `json:"code"`
	} `json:"problems"`
}

// journeyRoster is a unit's roster for a month, as far as the journey
// reads it.
type journeyRoster struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Revision int    `json:"revision"`
	TimeZone string `json:"timeZone"`
	Shifts   []struct {
		ID       string `json:"id"`
		Date     string `json:"date"`
		HolderID string `json:"holderId"`
		StartsAt string `json:"startsAt"`
		EndsAt   string `json:"endsAt"`
	} `json:"shifts"`
}

// AC-13 to AC-16 and AC-57, end to end: a Roster Manager imports, edits and
// publishes next month's roster of their ward, and a nurse of the ward gets
// an in-app notice and sees her shifts in the hospital's time, through the
// real vein-api server and database. The Org Admin vein-api create-org
// invited sets the organisation up first. Vitest checks the screens that
// send these calls.
//
// The subtests are one ordered sequence, each building on the ones before:
// never run them filtered with -run. The sequence stops at the first that
// fails, which reports the failure itself.
func TestAC14ARosterManagerImportsEditsAndPublishesAMonth(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "ros-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Roster Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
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
	admin, rosa, malee := newBrowser(), newBrowser(), newBrowser()
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code[1])
	// A new organisation's zone is Asia/Bangkok; the month is the one after
	// now there, so no date is fixed.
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
			admin.t, rosa.t, malee.t = t, t, t
			f(t)
		})
	}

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
		}{{rosa, "R001"}, {malee, "N001"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
	})

	// Suda's staff ID is in another case: staff IDs match ignoring it.
	file := rosterXLSX(t, month, map[string]map[int]string{
		"N001": {1: "ด", 2: "ช"},
		"n002": {1: "ช", 2: "ช ด"},
		"Z999": {1: "ช"},
	}, "N001", "n002", "Z999")
	var preview importResult
	step("AC-13/the Roster Manager checks a file: what it adds, and the unknown staff ID it leaves out", func(t *testing.T) {
		rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{}, http.StatusBadRequest)
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": file, "apply": false, "revision": 0}, http.StatusOK)
		preview = decodeAs[importResult](t, raw)
		if preview.Applied || preview.Status != "none" || preview.AddedCount != 5 || preview.ProblemCount != 1 ||
			len(preview.Problems) != 1 || preview.Problems[0].Code != "staff_id_unknown" || preview.Problems[0].Line != 4 ||
			preview.PlanFingerprint == "" {
			t.Errorf("preview = %s, want five shifts added and Z999 on line 4 left out", raw)
		}
		_, raw = rosa.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		if got := decodeAs[journeyRoster](t, raw); got.Status != "none" || len(got.Shifts) != 0 {
			t.Errorf("roster after a preview = %s, want none", raw)
		}
	})

	var draft journeyRoster
	step("AC-13/then imports it, and the valid content is a Draft only Roster Managers see", func(t *testing.T) {
		rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": file, "apply": true, "revision": 0}, http.StatusBadRequest)
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": file, "apply": true, "revision": 0,
			"planFingerprint": preview.PlanFingerprint}, http.StatusOK)
		if got := decodeAs[importResult](t, raw); !got.Applied || got.Status != "draft" || got.AddedCount != 5 {
			t.Errorf("import = %s", raw)
		}
		_, raw = rosa.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		draft = decodeAs[journeyRoster](t, raw)
		if draft.Status != "draft" || len(draft.Shifts) != 5 {
			t.Errorf("roster = %s, want a Draft of five shifts", raw)
		}
		_, raw = malee.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		if got := decodeAs[journeyRoster](t, raw); got.Status != "none" || len(got.Shifts) != 0 {
			t.Errorf("Malee sees %s, want no roster yet", raw)
		}
	})

	step("AC-14/AC-15/the Roster Manager edits single shifts of the Draft", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/shifts", map[string]string{"date": month.Date(3), "shiftTypeId": typeOf(t, rosa, "ช"),
			"holderId": people["R001"]}, http.StatusCreated)
		if s := decodeAs[map[string]any](t, raw); s["minRankId"] == nil || s["minRankId"] == "" {
			t.Errorf("shift = %s, want Rosa's rank as its minimum", raw)
		}
		removed := 0
		for _, s := range draft.Shifts {
			if s.HolderID == people["N002"] && s.Date == month.Date(2) && strings.Contains(s.StartsAt, "T20:00") {
				rosa.expect(http.MethodDelete, "/api/v1/shifts/"+s.ID, nil, http.StatusNoContent)
				removed++
			}
		}
		if removed != 1 {
			t.Errorf("removed %d of Suda's nights on day 2, want 1", removed)
		}
		// Malee cannot edit the ward's roster.
		malee.expect(http.MethodPost, rosterPath+"/shifts", map[string]string{"date": month.Date(4), "shiftTypeId": typeOf(t, malee, "ช"),
			"holderId": people["N001"]}, http.StatusForbidden)
	})

	step("AC-14/the Roster Manager publishes it, and the ward's members are told", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		draft = decodeAs[journeyRoster](t, raw)
		if len(draft.Shifts) != 5 {
			t.Errorf("roster = %s, want five shifts after the edits", raw)
		}
		resp, raw := rosa.do(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision - 1})
		if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), "roster_stale") {
			t.Errorf("publish at an old revision = %d %s, want 409 roster_stale", resp.StatusCode, raw)
		}
		_, raw = rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
		if got := decodeAs[map[string]any](t, raw); got["status"] != "published" || got["notified"] != float64(3) {
			t.Errorf("publish = %s, want Malee, Suda and Rosa told", raw)
		}
	})

	step("AC-14/AC-57/a nurse of the ward has a notice, and sees her shifts in the hospital's time", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		n := decodeAs[struct {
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
		}](t, raw)
		if n.Unread != 1 || len(n.Notices) != 1 || n.Notices[0].Kind != "roster.published" || n.Notices[0].Read ||
			n.Notices[0].Roster.UnitName != "Ward 5" || n.Notices[0].Roster.Month != month.String() {
			t.Fatalf("notices = %s, want one unread notice of Ward 5's %s", raw, month)
		}
		malee.expect(http.MethodPost, "/api/v1/notifications/read", map[string]any{}, http.StatusBadRequest)
		malee.expect(http.MethodPost, "/api/v1/notifications/read", map[string][]string{"ids": {n.Notices[0].ID}}, http.StatusNoContent)
		_, raw = malee.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		if got := decodeAs[struct {
			Unread int `json:"unread"`
		}](t, raw); got.Unread != 0 {
			t.Errorf("notices after reading = %s, want none unread", raw)
		}
		_, raw = malee.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		got := decodeAs[journeyRoster](t, raw)
		var night bool
		for _, s := range got.Shifts {
			if s.HolderID == people["N001"] && s.Date == month.Date(1) {
				night = s.StartsAt == month.Date(1)+"T20:00:00+07:00" && s.EndsAt == month.Date(2)+"T08:00:00+07:00"
			}
		}
		if got.Status != "published" || got.TimeZone != "Asia/Bangkok" || len(got.Shifts) != 5 || !night {
			t.Errorf("Malee's roster = %s, want it published, her night 20:00 to 08:00 Bangkok time", raw)
		}
	})

	step("AC-16/a re-import of the published roster is previewed first, then applied as previewed, a traded shift kept", func(t *testing.T) {
		// A trade (Plan 8) gives Malee's morning on day 2 to Rosa.
		orgID, err := org.IDBySlug(ctx, pool, slug)
		if err != nil {
			t.Fatal(err)
		}
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE shifts SET holder_id = $1, traded_at = now() WHERE holder_id = $2 AND shift_date = $3::date`,
				people["R001"], people["N001"], month.Date(2))
			return err
		})
		// The file drops Malee's traded morning, which stays as a conflict;
		// drops Suda's morning on day 1; and has a code no one knows on her
		// day 2, so that cell is left out and her morning that day held.
		less := rosterXLSX(t, month, map[string]map[int]string{"N001": {1: "ด"}, "N002": {2: "X"}, "r001": {3: "ช"}},
			"N001", "N002", "r001")
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": less, "apply": false, "revision": 0}, http.StatusOK)
		preview := decodeAs[importResult](t, raw)
		if preview.Applied || preview.Status != "published" || preview.Kept != 2 || preview.RemovedCount != 1 || preview.AddedCount != 0 ||
			preview.ProblemCount != 1 || len(preview.Problems) != 1 || preview.Problems[0].Code != "code_unknown" ||
			preview.Problems[0].Line != 3 || preview.ConflictCount != 1 {
			t.Fatalf("preview = %s, want Suda's morning on day 1 removed, her day 2 held and Malee's traded morning a conflict", raw)
		}
		resp, raw := rosa.do(http.MethodPost, rosterPath+"/import", map[string]any{"file": less, "apply": true,
			"revision": preview.Revision - 1, "planFingerprint": preview.PlanFingerprint})
		if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), "roster_stale") {
			t.Errorf("an import at an old revision = %d %s, want 409 roster_stale", resp.StatusCode, raw)
		}
		// The first file's preview is not this file's plan.
		resp, raw = rosa.do(http.MethodPost, rosterPath+"/import", map[string]any{"file": less, "apply": true,
			"revision": preview.Revision, "planFingerprint": previewFingerprint(t, rosa, rosterPath, file)})
		if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), "roster_stale") {
			t.Errorf("an import from another file's preview = %d %s, want 409 roster_stale", resp.StatusCode, raw)
		}
		_, raw = rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": less, "apply": true,
			"revision": preview.Revision, "planFingerprint": preview.PlanFingerprint}, http.StatusOK)
		if got := decodeAs[importResult](t, raw); !got.Applied || got.Status != "published" || got.RemovedCount != 1 ||
			got.Revision <= preview.Revision {
			t.Errorf("import = %s", raw)
		}
		_, raw = malee.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		got := decodeAs[journeyRoster](t, raw)
		// holders are each day's holders, by staff ID, in any order.
		holders := map[string]map[string]bool{}
		for _, s := range got.Shifts {
			if holders[s.Date] == nil {
				holders[s.Date] = map[string]bool{}
			}
			for staffID, id := range people {
				if id == s.HolderID {
					holders[s.Date][staffID] = true
				}
			}
		}
		if got.Status != "published" || len(got.Shifts) != 4 || len(holders[month.Date(1)]) != 1 || !holders[month.Date(1)]["N001"] ||
			len(holders[month.Date(2)]) != 2 || !holders[month.Date(2)]["R001"] || !holders[month.Date(2)]["N002"] ||
			len(holders[month.Date(3)]) != 1 || !holders[month.Date(3)]["R001"] {
			t.Errorf("Malee's roster = %s, want her night on day 1, Rosa's traded and Suda's held morning on day 2, Rosa's on day 3", raw)
		}
	})

	step("AC-13/the month's template comes back as the roster", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, rosterPath+"/template", nil, http.StatusOK)
		tmpl := decodeAs[struct {
			FileName string `json:"fileName"`
			File     []byte `json:"file"`
		}](t, raw)
		if tmpl.FileName != "Ward 5 "+month.String()+".xlsx" {
			t.Errorf("fileName = %q", tmpl.FileName)
		}
		_, raw = rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": tmpl.File, "apply": false, "revision": 0}, http.StatusOK)
		if got := decodeAs[importResult](t, raw); got.Kept != 4 || got.AddedCount != 0 || got.RemovedCount != 0 || got.ProblemCount != 0 {
			t.Errorf("the template imported again = %s, want everything kept", raw)
		}
	})
}

// previewFingerprint returns the plan fingerprint of a preview of
// file, as b asks for one at path.
func previewFingerprint(t *testing.T, b *browser, path string, file []byte) string {
	t.Helper()
	_, raw := b.expect(http.MethodPost, path+"/import", map[string]any{"file": file, "apply": false, "revision": 0}, http.StatusOK)
	return decodeAs[importResult](t, raw).PlanFingerprint
}

// typeOf returns the ID of the shift type with code, as b lists them.
func typeOf(t *testing.T, b *browser, code string) string {
	t.Helper()
	_, raw := b.expect(http.MethodGet, "/api/v1/shift-types", nil, http.StatusOK)
	for _, st := range decodeAs[[]struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	}](t, raw) {
		if st.Code == code {
			return st.ID
		}
	}
	t.Fatalf("shift types = %s, want %s", raw, code)
	return ""
}
