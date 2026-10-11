package main

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-47, AC-50, AC-51 and AC-61, end to end, through the real vein-api
// server and database: a published roster and a trade's notices reach the
// linked people's LINE with links to the app, the month is exported with
// the holder after the trade, the audit log shows the trade to its
// readers, and a person's data is downloaded and, once they leave, erased,
// the audit log keeping their name. LINE is a linetest.Messenger the test
// runs the notifier's round with, for this organisation alone; serve's own
// notifier is off, as envOf leaves it, and VEIN_LINE_PUSH is unset, so
// nothing here can reach LINE.
//
// The subtests are one ordered sequence, each building on the ones before:
// never run them filtered with -run. The sequence stops at the first that
// fails, and logs each step it skips.
func TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "ntf-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Notify Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if code == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatal(err)
	}
	// serve's notifier is off and its push is off: the only LINE here is
	// the messenger below. linePush is what serve builds its messenger with.
	if v := envOf(env)("VEIN_NOTIFY_INTERVAL"); v != "0" {
		t.Fatalf("VEIN_NOTIFY_INTERVAL = %q, want 0: serve's notifier must stay off", v)
	}
	if m, err := linePush(envOf(env)); m != nil || err != nil {
		t.Fatalf("linePush = %T, %v; want no messenger and no error: serve must not push to LINE", m, err)
	}
	addr, _, _ := startServe(t, envOf(env))
	newBrowser := func() *browser {
		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
		t.Cleanup(b.client.CloseIdleConnections)
		return b
	}
	admin, rosa, malee, nok := newBrowser(), newBrowser(), newBrowser(), newBrowser()
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code[1])
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	// The month after now in Bangkok: its 10th is at least 10 days away,
	// clear of the trade cutoff and of any reminder.
	month := roster.MonthAt(time.Now(), loc).Next()
	messenger := &linetest.Messenger{}
	appURL := func(s string) string { return "https://" + s + ".vein.example" }
	// round runs the notifier for this organisation alone, as serve's loop
	// does for each organisation with work.
	round := func(t *testing.T) notify.Pushed {
		t.Helper()
		d, err := notify.Round(ctx, pool, notify.Config{Messenger: messenger, AppURL: appURL}, time.Now(), []string{orgID})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			t.Logf("skipping %q: an earlier step failed", name)
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			admin.t, rosa.t, malee.t, nok.t = t, t, t, t
			f(t)
		})
	}
	need := func(t *testing.T, ids ...string) {
		t.Helper()
		for i := 0; i+1 < len(ids); i += 2 {
			if ids[i+1] == "" {
				t.Fatalf("%s is empty: run the whole sequence, not one step", ids[i])
			}
		}
	}

	const token = "test-channel-access-token-0002"
	var wardID, shiftID, listingID, requestID string
	people := map[string]string{}
	lineOf := map[string]string{"N001": "U" + strings.Repeat("a1", 16), "N002": "U" + strings.Repeat("b2", 16)}
	// onlyLinked fails the test unless every push so far went to Malee's or
	// Nok's LINE, through the organisation's channel.
	onlyLinked := func(t *testing.T) {
		t.Helper()
		for _, p := range messenger.Pushes() {
			if (p.To != lineOf["N001"] && p.To != lineOf["N002"]) || p.Token != token {
				t.Errorf("push %+v, want only Malee's and Nok's LINE, through the organisation's channel", p)
			}
		}
	}
	// pendingFor counts person personID's notices waiting for LINE.
	pendingFor := func(t *testing.T, personID string) int {
		t.Helper()
		var n int
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE person_id = $1 AND push_state = $2",
				personID, notice.PushPending).Scan(&n)
		})
		return n
	}
	step("AC-08/the Org Admin sets up a ward, staff, roles, and connects LINE", func(t *testing.T) {
		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		units := decodeAs[[]struct {
			ID string `json:"id"`
		}](t, raw)
		if len(units) == 0 {
			t.Fatalf("units = %s, want the root unit", raw)
		}
		// The morning on the 10th starts at 08:00 Bangkok time; it must be
		// clear of the org's trade cutoff for the trades to be possible.
		_, raw = admin.expect(http.MethodGet, "/api/v1/settings", nil, http.StatusOK)
		cutoff := decodeAs[struct {
			TradeCutoffHours int `json:"tradeCutoffHours"`
		}](t, raw).TradeCutoffHours
		starts := time.Date(month.Year, month.Month, 10, 8, 0, 0, 0, loc)
		if closes := starts.Add(-time.Duration(cutoff) * time.Hour); !time.Now().Add(time.Hour).Before(closes) {
			t.Fatalf("trade cutoff = %d hours: the morning of %s closes to trades at %s, too soon for the journey",
				cutoff, month.Date(10), closes)
		}
		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": units[0].ID, "name": "Ward 5"}, http.StatusCreated)
		wardID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"RN"}}, http.StatusCreated)
		trackID := decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Nok", "Nursing", "RN", "Ward 5"},
			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			people[p.StaffID] = p.ID
		}
		for _, id := range []string{"N001", "N002", "R001"} {
			if people[id] == "" {
				t.Fatalf("people = %s, want %s imported", raw, id)
			}
		}
		for _, a := range []struct{ staffID, role string }{
			{"R001", "roster_manager"}, {"R001", "approver"}, {"N001", "staff"}, {"N002", "staff"},
		} {
			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people[a.staffID], "unitId": wardID,
				"role": map[string]string{"builtin": a.role}}, http.StatusCreated)
		}
		for _, who := range []struct {
			b       *browser
			staffID string
		}{{rosa, "R001"}, {malee, "N001"}, {nok, "N002"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
		// Test values, in LINE's formats; nothing here calls LINE.
		admin.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "1234567890",
			"loginChannelSecret": "0123456789abcdef0123456789abcdef", "messagingAccessToken": token},
			http.StatusOK)
		// Linking LINE goes through LINE Login (AC-09), which internal/httpapi
		// tests with a fake LINE; here Malee and Nok are linked directly.
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			for _, staffID := range []string{"N001", "N002"} {
				if _, err := line.Link(ctx, tx, people[staffID], lineOf[staffID], time.Now(), time.Now()); err != nil {
					return err
				}
			}
			return nil
		})
	})

	step("AC-47/a published roster reaches Malee and Nok in LINE, leading to the roster", func(t *testing.T) {
		need(t, "wardID", wardID)
		path := "/api/v1/units/" + wardID + "/rosters/" + month.String()
		_, raw := rosa.expect(http.MethodPost, path+"/shifts", map[string]string{"date": month.Date(10),
			"shiftTypeId": typeOf(t, rosa, "ช"), "holderId": people["N001"]}, http.StatusCreated)
		shiftID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = rosa.expect(http.MethodGet, path, nil, http.StatusOK)
		draft := decodeAs[journeyRoster](t, raw)
		if draft.TimeZone != "Asia/Bangkok" {
			t.Fatalf("roster zone = %q, want Asia/Bangkok: the journey's month assumes it", draft.TimeZone)
		}
		rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
		if d := round(t); d.Sent != 2 || d.Unlinked != 1 || d.Failed != 0 || d.Retrying != 0 || d.NoChannel != 0 {
			t.Errorf("round = %+v, want Malee's and Nok's sent, and Rosa's in the app: she has no LINE", d)
		}
		for _, staffID := range []string{"N001", "N002"} {
			got := messenger.To(lineOf[staffID])
			if len(got) != 1 || !strings.Contains(got[0].Text, appURL(slug)+"/roster?month="+month.String()) {
				t.Errorf("%s's LINE = %+v, want the roster's link", staffID, got)
			}
		}
		onlyLinked(t)
		// A second round finds nothing left to push.
		if d := round(t); d.Sent != 0 || len(messenger.Pushes()) != 2 {
			t.Errorf("second round = %+v, %d pushes; want nothing pushed twice", d, len(messenger.Pushes()))
		}
	})

	step("AC-47/the trade's notices reach LINE, each with a link to the vein", func(t *testing.T) {
		need(t, "shiftID", shiftID)
		_, raw := malee.expect(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]string{"reason": "Family"},
			http.StatusCreated)
		listingID = decodeAs[journeyListing](t, raw).ID
		_, raw = nok.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil, http.StatusCreated)
		requestID = decodeAs[struct {
			Request struct {
				ID string `json:"id"`
			} `json:"request"`
		}](t, raw).Request.ID
		need(t, "listingID", listingID, "requestID", requestID)
		malee.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/pick", map[string]string{"requestId": requestID}, http.StatusOK)
		rosa.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/approve", map[string]string{"requestId": requestID}, http.StatusOK)
		if d := round(t); d.Sent != 4 || d.Failed != 0 || d.Retrying != 0 {
			t.Errorf("round = %+v, want Malee's and Nok's two trade notices each sent", d)
		}
		rosterLink := appURL(slug) + "/roster?month=" + month.String()
		link := appURL(slug) + "/shifts/detail?id=" + shiftID
		// Each has the roster's message, then two of the trade's, each
		// leading to the shift. Who is told what is checked notice by notice
		// in notify_journey_qa_test.go.
		for _, staffID := range []string{"N001", "N002"} {
			got := messenger.To(lineOf[staffID])
			if len(got) != 3 {
				t.Errorf("%s's LINE has %d messages, want 3: %+v", staffID, len(got), got)
				continue
			}
			if !strings.Contains(got[0].Text, rosterLink) {
				t.Errorf("%s's first message %q, want the roster's link", staffID, got[0].Text)
			}
			for _, p := range got[1:] {
				if !strings.Contains(p.Text, link) {
					t.Errorf("%s's message %q, want a link to the vein", staffID, p.Text)
				}
			}
		}
		onlyLinked(t)
	})

	step("AC-51/the Roster Manager exports the month: Nok holds Malee's morning", func(t *testing.T) {
		need(t, "wardID", wardID)
		_, raw := rosa.expect(http.MethodGet, "/api/v1/units/"+wardID+"/rosters/"+month.String()+"/export?lang=en", nil, http.StatusOK)
		got := decodeAs[struct {
			FileName string `json:"fileName"`
			File     []byte `json:"file"`
		}](t, raw)
		if !strings.HasSuffix(got.FileName, ".xlsx") {
			t.Errorf("file name = %q, want an .xlsx", got.FileName)
		}
		book, err := excelize.OpenReader(bytes.NewReader(got.File))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = book.Close() }() // read only; nothing to flush
		rows, err := book.GetRows("Roster")
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 3 || len(rows[2]) < 9 || rows[2][0] != month.Date(10) || rows[2][5] != "N002" || rows[2][6] != "Nok" ||
			rows[2][7] != "Malee" || rows[2][8] != "Yes" {
			t.Errorf("export = %q, want Nok holding Malee's morning, traded", rows)
		}
		malee.expect(http.MethodGet, "/api/v1/units/"+wardID+"/rosters/"+month.String()+"/export", nil, http.StatusForbidden)
	})

	step("AC-50/the approver reads the trade in the audit log; staff may not", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, "/api/v1/audit-events?action=listing", nil, http.StatusOK)
		var actions []string
		for _, e := range decodeAs[struct {
			Events []struct {
				Action string `json:"action"`
			} `json:"events"`
		}](t, raw).Events {
			actions = append(actions, e.Action)
		}
		if !slices.Contains(actions, "listing.released") || !slices.Contains(actions, "listing.approved") {
			t.Errorf("Rosa's audit log = %v, want the release and the approval", actions)
		}
		for _, a := range actions {
			if !strings.HasPrefix(a, "listing.") {
				t.Errorf("Rosa's audit log for listing has %q, want only the listing family", a)
			}
		}
		malee.expect(http.MethodGet, "/api/v1/audit-events", nil, http.StatusForbidden)
	})

	step("AC-61/Malee downloads her data; once she leaves, it is erased and the log keeps her name", func(t *testing.T) {
		need(t, "people", people["N001"], "shiftID", shiftID, "listingID", listingID)
		_, raw := malee.expect(http.MethodGet, "/api/v1/my-data", nil, http.StatusOK)
		mine := decodeAs[struct {
			Person struct {
				Name string `json:"name"`
			} `json:"person"`
			LINE *struct {
				UserID string `json:"userId"`
			} `json:"line"`
			Listings []struct {
				Reason string `json:"reason"`
			} `json:"listings"`
		}](t, raw)
		if mine.Person.Name != "Malee" || mine.LINE == nil || mine.LINE.UserID != lineOf["N001"] ||
			len(mine.Listings) != 1 || mine.Listings[0].Reason != "Family" {
			t.Errorf("Malee's data = %s, want her name, LINE and listing with its reason", raw)
		}
		// Nok puts the morning she took up for trade and picks Malee's
		// request: Malee's notice of the pick waits for the next round, which
		// does not come before she is erased.
		_, raw = nok.expect(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]string{"reason": "Exam"},
			http.StatusCreated)
		again := decodeAs[journeyListing](t, raw).ID
		_, raw = malee.expect(http.MethodPost, "/api/v1/listings/"+again+"/requests", nil, http.StatusCreated)
		hers := decodeAs[struct {
			Request struct {
				ID string `json:"id"`
			} `json:"request"`
		}](t, raw).Request.ID
		need(t, "listing", again, "request", hers)
		nok.expect(http.MethodPost, "/api/v1/listings/"+again+"/pick", map[string]string{"requestId": hers}, http.StatusOK)
		if n := pendingFor(t, people["N001"]); n == 0 {
			t.Fatal("Malee has no notice waiting for LINE, want the pick's: the check below would prove nothing")
		}
		// An active person is deactivated before she is erased.
		admin.expect(http.MethodPost, "/api/v1/people/"+people["N001"]+"/erase", nil, http.StatusConflict)
		admin.expect(http.MethodPut, "/api/v1/people/"+people["N001"]+"/active", map[string]bool{"active": false}, http.StatusOK)
		admin.expect(http.MethodPost, "/api/v1/people/"+people["N001"]+"/erase", nil, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people/"+people["N001"]+"/data", nil, http.StatusOK)
		erased := decodeAs[struct {
			Person struct {
				StaffID string `json:"staffId"`
				Name    string `json:"name"`
			} `json:"person"`
			LINE    *struct{} `json:"line"`
			Actions []struct {
				Target string `json:"target"`
			} `json:"actions"`
		}](t, raw)
		// Her name stays only where the audit log references it: the
		// actions her data reads from it (AC-61).
		inLog := 0
		for _, a := range erased.Actions {
			if a.Target == "Malee" {
				inLog++
			}
		}
		if inLog == 0 {
			t.Errorf("Malee's data after erasure = %s, want actions the audit log names her in", raw)
		}
		if erased.Person.Name == "Malee" || erased.Person.StaffID == "N001" || erased.LINE != nil ||
			strings.Count(string(raw), "Malee") != inLog || strings.Contains(string(raw), lineOf["N001"]) ||
			strings.Contains(string(raw), "Family") {
			t.Errorf("Malee's data after erasure = %s, want her name but in the audit log, her LINE and reason gone", raw)
		}
		_, raw = admin.expect(http.MethodGet, "/api/v1/audit-events?action=listing.released", nil, http.StatusOK)
		released := 0
		for _, e := range decodeAs[struct {
			Events []struct {
				Actor struct {
					Name string `json:"name"`
				} `json:"actor"`
				Target struct {
					ID string `json:"id"`
				} `json:"target"`
				After map[string]string `json:"after"`
			} `json:"events"`
		}](t, raw).Events {
			if e.Target.ID == shiftID && e.After["listingId"] == listingID && e.Actor.Name == "Malee" {
				released++
			}
		}
		if released != 1 {
			t.Errorf("audit log = %s, want Malee's release still in her name", raw)
		}
		// Her notice that was waiting went with her LINE link: the next round
		// sends nothing to her old LINE.
		if n := pendingFor(t, people["N001"]); n != 0 {
			t.Errorf("Malee has %d notices left after her erasure, want none", n)
		}
		before := len(messenger.To(lineOf["N001"]))
		round(t)
		if got := len(messenger.To(lineOf["N001"])); got != before {
			t.Errorf("Malee's old LINE got %d more messages after her erasure, want none", got-before)
		}
		onlyLinked(t)
	})
}
