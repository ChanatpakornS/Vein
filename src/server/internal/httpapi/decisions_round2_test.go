package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// vacancy posts a vacancy on day day of Ward 5A's month as the Surgery
// approver and returns its listing.
func (tr trading) vacancy(t *testing.T, day int) listingBody {
	t.Helper()
	return decodeBody[postedBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/vacancies",
		map[string]string{"date": tr.month.Date(day), "shiftTypeId": tr.morning.ID}, http.StatusCreated)).Listing
}

// requestOn has c request listing listingID and returns the request.
func requestOn(t *testing.T, c *client, listingID string) requestBody {
	t.Helper()
	return decodeBody[madeRequestBody](t, c.mustDo(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil,
		http.StatusCreated)).Request
}

// queueOf returns the IDs of the listings in c's approvals queue.
func queueOf(t *testing.T, c *client) []string {
	t.Helper()
	got := decodeBody[approvalsBody](t, c.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
	ids := []string{}
	for _, a := range got.Approvals {
		ids = append(ids, a.Listing.ID)
	}
	return ids
}

// decisionRequests returns the IDs of the requests c is shown to decide
// on listing listingID.
func decisionRequests(t *testing.T, c *client, listingID string) []string {
	t.Helper()
	got := decodeBody[decisionBody](t, c.mustDo(http.MethodGet, "/api/v1/listings/"+listingID+"/decision", nil, http.StatusOK))
	ids := []string{}
	for _, r := range got.Requests {
		ids = append(ids, r.ID)
	}
	return ids
}

// AC-33 and AC-34 for a vacancy: each request is routed on its own,
// leaving out its requester, as an approval of it is. The queue shows the
// vacancy to an approver any request is routed to, and the decision shows
// them only those requests.
func TestAC33AC34AVacancyIsRoutedPerRequest(t *testing.T) {
	tr := setUpTrading(t)
	// Wanda approves at Ward 5A, the nearest level; the Surgery approver is
	// above her.
	wanda := tr.approverAt(t, "P0010", "Wanda", tr.ward.ID, rbac.Approver)
	tr.assign(t, wanda.ID, tr.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	wandaC := tr.signedIn(t, wanda)
	v := tr.vacancy(t, 20)
	own := requestOn(t, wandaC, v.ID)
	t.Run("AC-34/the only request is Wanda's: it goes past her to Surgery", func(t *testing.T) {
		if got := queueOf(t, wandaC); len(got) != 0 {
			t.Errorf("Wanda's queue = %v, want none", got)
		}
		if got := queueOf(t, tr.approver); len(got) != 1 || got[0] != v.ID {
			t.Errorf("Surgery's queue = %v, want the vacancy", got)
		}
		if got := decisionRequests(t, tr.approver, v.ID); len(got) != 1 || got[0] != own.ID {
			t.Errorf("Surgery's decision = %v, want Wanda's request", got)
		}
		expectError(t, wandaC.do(http.MethodGet, "/api/v1/listings/"+v.ID+"/decision", nil), http.StatusForbidden,
			"approver_conflict")
	})
	cat := requestOn(t, tr.catC, v.ID)
	t.Run("AC-33/Cat's request goes to Wanda, Wanda's to Surgery", func(t *testing.T) {
		if got := queueOf(t, wandaC); len(got) != 1 || got[0] != v.ID {
			t.Errorf("Wanda's queue = %v, want the vacancy", got)
		}
		if got := decisionRequests(t, wandaC, v.ID); len(got) != 1 || got[0] != cat.ID {
			t.Errorf("Wanda's decision = %v, want Cat's request", got)
		}
		if got := decisionRequests(t, tr.approver, v.ID); len(got) != 1 || got[0] != own.ID {
			t.Errorf("Surgery's decision = %v, want Wanda's request", got)
		}
		expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+v.ID+"/approve", map[string]string{"requestId": cat.ID}),
			http.StatusForbidden, "forbidden")
	})
	t.Run("AC-33/Surgery approves Wanda's request", func(t *testing.T) {
		got := decodeBody[pickedBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+v.ID+"/approve",
			map[string]string{"requestId": own.ID}, http.StatusOK))
		if got.Listing.State != "approved" {
			t.Errorf("approve = %+v", got)
		}
	})
}

// A request of another listing is not found on this one, before any
// check of who may decide.
func TestAC33ARequestOfAnotherListingIsNotFound(t *testing.T) {
	tr := setUpTrading(t)
	first, second := tr.vacancy(t, 20), tr.vacancy(t, 21)
	requestOn(t, tr.catC, first.ID)
	// The approver asks for the second vacancy: named on the first, their
	// own request must not make them a party to it.
	tr.assign(t, tr.personByStaffID(t, "P0001").ID, tr.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	other := requestOn(t, tr.approver, second.ID)
	for _, action := range []string{"approve", "reject"} {
		t.Run("AC-33/"+action+" with a request of another listing answers not_found", func(t *testing.T) {
			expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+first.ID+"/"+action,
				map[string]string{"requestId": other.ID}), http.StatusNotFound, "not_found")
		})
	}
	l, _ := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	t.Run("AC-33/a release with a request of another listing answers not_found", func(t *testing.T) {
		expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/reject",
			map[string]string{"requestId": other.ID}), http.StatusNotFound, "not_found")
	})
}

// AC-40: a reassignment to a person out of the caller's reach answers
// not_eligible with only the eligibility checks that person fails, none
// of their schedule's results.
func TestAC40AReassignmentOutOfReachCarriesOnlyTheFailedEligibility(t *testing.T) {
	tr := setUpTrading(t)
	tr.outsider(t)
	eveID := tr.personByStaffID(t, "N0009").ID
	tr.toCutoff(t)
	paula := tr.signedIn(t, tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver))
	e := expectError(t, paula.do(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
		map[string]any{"personId": eveID, "reason": "Ann is sick"}), http.StatusConflict, "not_eligible")
	r := reportIn(t, e)
	if len(r.Results) == 0 {
		t.Fatalf("report = %+v, want the failed eligibility", r)
	}
	for _, x := range r.Results {
		if x.Rule != rules.Eligibility || x.Passed {
			t.Errorf("result %+v in the report, want failed eligibility only", x)
		}
	}
}

// AC-33: approve and reject take the organisation's lock before they read
// the caller's grants and the routing, so a unit move that commits while
// the decision waits is the tree the decision is authorised on: once Ward
// 5A has moved out of Surgery, Surgery's approver no longer decides its
// trades.
func TestAC33ADecisionIsAuthorisedUnderTheOrganisationsLock(t *testing.T) {
	for _, action := range []string{"approve", "reject"} {
		t.Run("AC-33/"+action+" waits for a unit move and is then forbidden", func(t *testing.T) {
			tr := setUpTrading(t)
			l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
			medicine := tr.unit(t, "Medicine")
			ctx := context.Background()
			move := testdb.BeginInOrg(t, tr.pool, tr.org.ID, pgx.ReadCommitted)
			if err := org.MoveUnit(ctx, move, tr.ward.ID, medicine.ID); err != nil {
				t.Fatal(err)
			}
			holder := testdb.BackendPID(t, move)
			done := make(chan *http.Response, 1)
			go func() {
				done <- tr.approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/"+action, map[string]string{"requestId": cat.ID})
			}()
			admin := testdb.Admin(t)
			for blocked := false; !blocked; {
				if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY (pg_blocking_pids(pid)))",
					holder).Scan(&blocked); err != nil {
					t.Fatal(err)
				}
				select {
				case res := <-done:
					t.Fatalf("%s answered %d before the move committed", action, res.StatusCode)
				case <-time.After(20 * time.Millisecond):
				}
			}
			if err := move.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			expectError(t, <-done, http.StatusForbidden, "forbidden")
			if got, ok := tr.listing(t, l.ID); !ok || got.State != trade.Pending {
				t.Errorf("listing = %+v, want still pending", got)
			}
		})
	}
}

// AC-33: the approvals queue leaves out a listing whose roster is not
// published, which the decision answers as not found.
func TestAC33TheQueueLeavesOutAListingOfADraftRoster(t *testing.T) {
	tr := setUpTrading(t)
	l, _ := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	if got := queueOf(t, tr.approver); len(got) != 1 || got[0] != l.ID {
		t.Fatalf("queue = %v, want the listing", got)
	}
	if _, err := testdb.Admin(t).Exec(context.Background(),
		`UPDATE rosters SET status = 'draft', published_at = NULL WHERE id = (SELECT roster_id FROM shifts WHERE id = $1)`, tr.annShift.ID); err != nil {
		t.Fatal(err)
	}
	if got := queueOf(t, tr.approver); len(got) != 0 {
		t.Errorf("queue = %v, want none", got)
	}
	expectError(t, tr.approver.do(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil), http.StatusNotFound, "not_found")
}
