package main

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA acceptance for VEIN-111, through the real vein-api server and database.
// The developer's journey counts each person's LINE messages over the whole
// trade; this one runs the notifier's round after each trade action, so each
// AC-47 event is proved to reach exactly the recipients the story names, in
// LINE and in the app, and that AC-50's audit log shows the Org Admin all
// events and the approver only those in their scope, with actor, target and
// time. LINE is a linetest.Messenger; serve's notifier is off and
// VEIN_LINE_PUSH is unset, so nothing here can reach LINE.
//
// The subtests are one ordered sequence; never run them filtered with -run.
func TestAC47AC50QAEachTradeEventReachesItsRecipientsAndTheLogIsScoped(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "ntq-" + randomHexString(t, 5)
	var out strings.Builder
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "QA Notify Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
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
	if v := envOf(env)("VEIN_NOTIFY_INTERVAL"); v != "0" {
		t.Fatalf("VEIN_NOTIFY_INTERVAL = %q, want 0: serve's notifier must stay off", v)
	}
	if v := envOf(env)("VEIN_LINE_PUSH"); v != "" {
		t.Fatalf("VEIN_LINE_PUSH = %q, want unset: serve must not push to LINE", v)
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
	month := roster.MonthAt(time.Now(), loc).Next()
	messenger := &linetest.Messenger{}
	appURL := func(s string) string { return "https://" + s + ".vein.example" }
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

	const token = "test-channel-access-token-qa-0003"
	var wardID, shiftID, listingID, requestID string
	people := map[string]string{}
	lineOf := map[string]string{"N001": "U" + strings.Repeat("c3", 16), "N002": "U" + strings.Repeat("d4", 16)}
	// seen is how many of each person's LINE messages earlier steps read.
	seen := map[string]int{}
	// newTo returns the LINE messages staffID got since the last call.
	newTo := func(staffID string) []linetest.Push {
		got := messenger.To(lineOf[staffID])
		fresh := got[seen[staffID]:]
		seen[staffID] = len(got)
		return fresh
	}
	// says reports whether a message is of the kind its English or Thai
	// words name.
	says := func(text string, words ...string) bool {
		for _, w := range words {
			if strings.Contains(text, w) {
				return true
			}
		}
		return false
	}
	requested := []string{"Someone requested your shift", "มีคนขอรับเวร"}
	picked := []string{"A taker was picked for", "เลือกผู้รับเวร"}
	approved := []string{"is approved.", "อนุมัติการเปลี่ยนเวร"}
	// expectOne fails unless staffID got exactly one new LINE message, of
	// the kind words name, through the organisation's channel, leading to
	// the vein.
	expectOne := func(t *testing.T, staffID string, words []string) {
		t.Helper()
		got := newTo(staffID)
		if len(got) != 1 {
			t.Errorf("%s's new LINE messages = %+v, want exactly one %q", staffID, got, words[0])
			return
		}
		link := "https://" + slug + ".vein.example/shifts/detail?id=" + shiftID
		if !says(got[0].Text, words...) || !strings.Contains(got[0].Text, link) || got[0].Token != token {
			t.Errorf("%s's LINE message = %+v, want %q with a link to the vein, through the organisation's channel", staffID, got[0], words[0])
		}
	}
	expectNone := func(t *testing.T, staffID string) {
		t.Helper()
		if got := newTo(staffID); len(got) != 0 {
			t.Errorf("%s's new LINE messages = %+v, want none", staffID, got)
		}
	}
	// inApp returns the kinds of b's in-app notices about the shift.
	inApp := func(t *testing.T, b *browser) []string {
		t.Helper()
		_, raw := b.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		var kinds []string
		for _, n := range decodeAs[struct {
			Notices []struct {
				Kind    string `json:"kind"`
				ShiftID string `json:"shiftId"`
			} `json:"notices"`
		}](t, raw).Notices {
			if n.ShiftID == shiftID {
				kinds = append(kinds, n.Kind)
			}
		}
		slices.Sort(kinds)
		return kinds
	}

	step("AC-47/setup: a ward, Malee and Nok linked to LINE, Rosa approving with no LINE, a published morning", func(t *testing.T) {
		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		units := decodeAs[[]struct {
			ID string `json:"id"`
		}](t, raw)
		if len(units) == 0 {
			t.Fatalf("units = %s, want the root unit", raw)
		}
		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": units[0].ID, "name": "Ward 7"}, http.StatusCreated)
		wardID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"RN"}}, http.StatusCreated)
		trackID := decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 7"}, []any{"N002", "Nok", "Nursing", "RN", "Ward 7"},
			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 7"})
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			people[p.StaffID] = p.ID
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
		admin.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "1234567891",
			"loginChannelSecret": "abcdef0123456789abcdef0123456789", "messagingAccessToken": token}, http.StatusOK)
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			for _, staffID := range []string{"N001", "N002"} {
				if _, err := line.Link(ctx, tx, people[staffID], lineOf[staffID], time.Now(), time.Now()); err != nil {
					return err
				}
			}
			return nil
		})
		path := "/api/v1/units/" + wardID + "/rosters/" + month.String()
		_, raw = rosa.expect(http.MethodPost, path+"/shifts", map[string]string{"date": month.Date(10),
			"shiftTypeId": typeOf(t, rosa, "ช"), "holderId": people["N001"]}, http.StatusCreated)
		shiftID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = rosa.expect(http.MethodGet, path, nil, http.StatusOK)
		draft := decodeAs[journeyRoster](t, raw)
		rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
		round(t)
		newTo("N001")
		newTo("N002")
		need(t, "wardID", wardID, "shiftID", shiftID)
	})

	step("AC-47/a new request reaches the holder alone", func(t *testing.T) {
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
		if d := round(t); d.Sent != 1 || d.Failed != 0 || d.Retrying != 0 || d.NoChannel != 0 {
			t.Errorf("round = %+v, want only Malee's request notice sent", d)
		}
		expectOne(t, "N001", requested)
		expectNone(t, "N002")
		if got := inApp(t, malee); !slices.Equal(got, []string{"trade.requested"}) {
			t.Errorf("Malee's in-app notices = %v, want trade.requested", got)
		}
		if got := inApp(t, rosa); len(got) != 0 {
			t.Errorf("Rosa's in-app notices = %v, want none yet: a new request is the holder's", got)
		}
	})

	step("AC-47/a pick reaches the requester in LINE and the routed approver in the app", func(t *testing.T) {
		need(t, "listingID", listingID, "requestID", requestID)
		malee.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/pick", map[string]string{"requestId": requestID}, http.StatusOK)
		if d := round(t); d.Sent != 1 || d.Unlinked < 1 || d.Failed != 0 || d.Retrying != 0 {
			t.Errorf("round = %+v, want Nok's pick notice sent and Rosa's in the app: she has no LINE", d)
		}
		expectOne(t, "N002", picked)
		expectNone(t, "N001")
		if got := inApp(t, nok); !slices.Equal(got, []string{"trade.picked"}) {
			t.Errorf("Nok's in-app notices = %v, want trade.picked", got)
		}
		if got := inApp(t, rosa); !slices.Equal(got, []string{"trade.picked"}) {
			t.Errorf("Rosa's in-app notices = %v, want trade.picked: she is the routed approver", got)
		}
	})

	step("AC-47/an approval reaches the holder and the taker", func(t *testing.T) {
		need(t, "listingID", listingID, "requestID", requestID)
		rosa.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/approve", map[string]string{"requestId": requestID}, http.StatusOK)
		if d := round(t); d.Sent != 2 || d.Failed != 0 || d.Retrying != 0 {
			t.Errorf("round = %+v, want Malee's and Nok's approval notices sent", d)
		}
		expectOne(t, "N001", approved)
		expectOne(t, "N002", approved)
		if got := inApp(t, malee); !slices.Equal(got, []string{"trade.approved", "trade.requested"}) {
			t.Errorf("Malee's in-app notices = %v, want trade.requested and trade.approved", got)
		}
		if got := inApp(t, nok); !slices.Equal(got, []string{"trade.approved", "trade.picked"}) {
			t.Errorf("Nok's in-app notices = %v, want trade.picked and trade.approved", got)
		}
		for _, p := range messenger.Pushes() {
			if p.To != lineOf["N001"] && p.To != lineOf["N002"] {
				t.Errorf("push %+v, want only Malee's and Nok's LINE", p)
			}
		}
	})

	type event struct {
		At    time.Time `json:"at"`
		Actor struct {
			Name string `json:"name"`
		} `json:"actor"`
		Action string `json:"action"`
		Target struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		} `json:"target"`
	}
	events := func(t *testing.T, b *browser, action string) []event {
		t.Helper()
		_, raw := b.expect(http.MethodGet, "/api/v1/audit-events?action="+action, nil, http.StatusOK)
		return decodeAs[struct {
			Events []event `json:"events"`
		}](t, raw).Events
	}

	step("AC-50/the approval is logged with its actor, target and time", func(t *testing.T) {
		need(t, "listingID", listingID)
		got := events(t, rosa, "listing.approved")
		if len(got) != 1 || got[0].Actor.Name != "Rosa" || got[0].Target.ID == "" || got[0].At.IsZero() ||
			time.Since(got[0].At) > time.Hour {
			t.Errorf("Rosa's listing.approved events = %+v, want one, by Rosa, with its target and time", got)
		}
	})

	step("AC-50/the Org Admin sees the organisation's LINE change; the ward's approver does not", func(t *testing.T) {
		if got := events(t, admin, "org.line_connected"); len(got) != 1 || got[0].Actor.Name != "Somchai" {
			t.Errorf("admin's org.line_connected events = %+v, want one, by Somchai", got)
		}
		if got := events(t, rosa, "org.line_connected"); len(got) != 0 {
			t.Errorf("Rosa's org.line_connected events = %+v, want none: it is outside her ward", got)
		}
		// The ward's trade is in both.
		if got := events(t, admin, "listing.approved"); len(got) != 1 {
			t.Errorf("admin's listing.approved events = %+v, want the ward's one", got)
		}
	})
}
