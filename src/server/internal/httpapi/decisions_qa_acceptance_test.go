package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qa092Decision is a committed trade_decisions row as QA reads it.
type qa092Decision struct {
	outcome, decidedBy, takerID, reason string
	override                            bool
	results                             int
}

// qa092Decisions returns shift shiftID's committed decisions, oldest first.
func (tr trading) qa092Decisions(t *testing.T, shiftID string) []qa092Decision {
	t.Helper()
	var out []qa092Decision
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT outcome, decided_by::text, coalesce(taker_id::text, ''), coalesce(reason, ''), override,
			       jsonb_array_length(results)
			FROM trade_decisions WHERE shift_id = $1 ORDER BY decided_at`, shiftID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (qa092Decision, error) {
			var d qa092Decision
			err := row.Scan(&d.outcome, &d.decidedBy, &d.takerID, &d.reason, &d.override, &d.results)
			return d, err
		})
		return err
	})
	return out
}

// qa092Ask has c request listing id and returns the request.
func qa092Ask(t *testing.T, c *client, id string) requestBody {
	t.Helper()
	return decodeBody[madeRequestBody](t, c.mustDo(http.MethodPost, "/api/v1/listings/"+id+"/requests", nil, http.StatusCreated)).Request
}

// AC-34: when the only approver at every level is a party to the trade,
// it goes to the Org Admins, who may then decide it; the party may not.
func TestAC34QANoEligibleApproverLeftGoesToTheOrgAdmins(t *testing.T) {
	tr := setUpTrading(t)
	// P0001, the only Approver (at Surgery), also trades at Ward 5A and
	// takes Ann's shift: no eligible approver is left at any level.
	p1 := tr.personByStaffID(t, "P0001")
	tr.assign(t, p1.ID, tr.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	l, taken := tr.listed(t, tr.annC, tr.annShift.ID, tr.approver)
	approve := map[string]string{"requestId": taken.ID}
	t.Run("AC-34/the picked requester, the only approver, cannot decide", func(t *testing.T) {
		expectError(t, tr.approver.do(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil), http.StatusForbidden, "approver_conflict")
		expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", approve), http.StatusForbidden,
			"approver_conflict")
		got := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
		if len(got.Approvals) != 0 {
			t.Errorf("the party's approvals = %+v, want none", got.Approvals)
		}
	})
	t.Run("AC-34/the Org Admin has it in their queue", func(t *testing.T) {
		got := decodeBody[approvalsBody](t, tr.admin.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
		if len(got.Approvals) != 1 || got.Approvals[0].Listing.ID != l.ID {
			t.Errorf("admin's approvals = %+v, want the listing", got.Approvals)
		}
	})
	t.Run("AC-34/the Org Admin decides it", func(t *testing.T) {
		d := decodeBody[decisionBody](t, tr.admin.mustDo(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil, http.StatusOK))
		if len(d.Requests) != 1 || d.Requests[0].ID != taken.ID {
			t.Errorf("admin's decision = %+v", d)
		}
		got := decodeBody[pickedBody](t, tr.admin.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", approve, http.StatusOK))
		if got.Listing.State != "approved" {
			t.Errorf("approve = %+v", got)
		}
	})
}

// AC-36: an approval declines the other live requests and saves the rule
// results with the decision.
func TestAC36QAApprovalDeclinesTheOthersAndSavesTheResults(t *testing.T) {
	tr := setUpTrading(t)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{}, http.StatusCreated))
	cat := qa092Ask(t, tr.catC, l.ID)
	dee := qa092Ask(t, tr.deeC, l.ID)
	tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": cat.ID}, http.StatusOK)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", map[string]string{"requestId": cat.ID}, http.StatusOK)
	t.Run("AC-36/the other request is declined", func(t *testing.T) {
		if r := tr.request(t, dee.ID); r.State != trade.RequestDeclined {
			t.Errorf("Dee's request = %s, want declined", r.State)
		}
		if r := tr.request(t, cat.ID); r.State != trade.RequestApproved {
			t.Errorf("Cat's request = %s, want approved", r.State)
		}
	})
	t.Run("AC-36/the rule results are saved with the decision", func(t *testing.T) {
		ds := tr.qa092Decisions(t, tr.annShift.ID)
		if len(ds) != 1 || ds[0].outcome != "approved" || ds[0].takerID != tr.cat.ID || ds[0].results == 0 {
			t.Errorf("decisions = %+v, want one approval to Cat with results", ds)
		}
	})
}

// AC-39: a rejection returns the listing to OPEN and the other requests
// stay active.
func TestAC39QARejectionKeepsTheOtherRequestsActive(t *testing.T) {
	tr := setUpTrading(t)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{}, http.StatusCreated))
	cat := qa092Ask(t, tr.catC, l.ID)
	dee := qa092Ask(t, tr.deeC, l.ID)
	tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": dee.ID}, http.StatusOK)
	t.Run("AC-39/a rejection without a reason is accepted", func(t *testing.T) {
		got := decodeBody[listingBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/reject",
			map[string]string{"requestId": dee.ID}, http.StatusOK))
		if got.State != "open" {
			t.Errorf("listing = %+v, want open", got)
		}
	})
	t.Run("AC-39/the other request stays active and the rejected one is rejected", func(t *testing.T) {
		if r := tr.request(t, cat.ID); r.State != trade.RequestActive {
			t.Errorf("Cat's request = %s, want active", r.State)
		}
		if r := tr.request(t, dee.ID); r.State != trade.RequestRejected {
			t.Errorf("Dee's request = %s, want rejected", r.State)
		}
	})
	t.Run("AC-39/the holder may pick the other request", func(t *testing.T) {
		tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": cat.ID}, http.StatusOK)
	})
}

// AC-37: an approval with override is recorded in the audit log, with its
// reason.
func TestAC37QAAnOverrideIsRecordedInTheAuditLog(t *testing.T) {
	tr := setUpTrading(t)
	tr.setRule(t, rules.Duty, rules.Setting{Severity: rules.Override, Limit: 60})
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	olive := tr.approverAt(t, "P0012", "Olive", tr.surgery.ID, rbac.Approver, rbac.RuleOverride)
	oliveC := tr.signedIn(t, olive)
	t.Run("AC-37/an approval with override is not available without a reason", func(t *testing.T) {
		expectError(t, oliveC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
			map[string]any{"requestId": cat.ID, "override": true, "reason": "   "}), http.StatusUnprocessableEntity, "reason_required")
	})
	oliveC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
		map[string]any{"requestId": cat.ID, "override": true, "reason": "Short-staffed"}, http.StatusOK)
	t.Run("AC-37/the audit log records the override and its reason", func(t *testing.T) {
		evs := tr.events(t, "listing.approved")
		if len(evs) != 1 || evs[0].ActorPersonID != olive.ID || evs[0].After["override"] != "true" ||
			evs[0].After["reason"] != "Short-staffed" {
			t.Errorf("listing.approved events = %+v", evs)
		}
	})
	t.Run("AC-37/the decision is saved as an override", func(t *testing.T) {
		ds := tr.qa092Decisions(t, tr.annShift.ID)
		if len(ds) != 1 || !ds[0].override || ds[0].reason != "Short-staffed" || ds[0].decidedBy != olive.ID {
			t.Errorf("decisions = %+v", ds)
		}
	})
}

// AC-40: a failing check at Block also needs Rule Override in an
// emergency reassignment; the reassignment is audited.
func TestAC40QAABlockFailureNeedsRuleOverrideToReassign(t *testing.T) {
	tr := setUpTrading(t)
	tr.setRule(t, rules.Duty, rules.Setting{Severity: rules.Block, Limit: 60})
	tr.toCutoff(t)
	paula := tr.signedIn(t, tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver))
	olive := tr.approverAt(t, "P0012", "Olive", tr.surgery.ID, rbac.Approver, rbac.RuleOverride)
	oliveC := tr.signedIn(t, olive)
	path := "/api/v1/shifts/" + tr.annShift.ID
	t.Run("AC-40/the candidates show the Block failure", func(t *testing.T) {
		got := decodeBody[candidatesBody](t, oliveC.mustDo(http.MethodGet, path+"/candidates", nil, http.StatusOK))
		found := false
		for _, c := range got.Candidates {
			if c.Person.ID == tr.dee.ID {
				found = c.Report.Outcome == "block" && len(c.Report.Results) > 0
			}
		}
		if !found {
			t.Errorf("candidates = %+v, want Dee shown blocked with results", got.Candidates)
		}
	})
	t.Run("AC-40/without override the Block failure refuses", func(t *testing.T) {
		expectError(t, paula.do(http.MethodPost, path+"/reassign", map[string]any{"personId": tr.dee.ID, "reason": "Ann is sick"}),
			http.StatusConflict, "override_required")
	})
	t.Run("AC-40/without Rule Override the Block failure is not overridden", func(t *testing.T) {
		expectError(t, paula.do(http.MethodPost, path+"/reassign",
			map[string]any{"personId": tr.dee.ID, "reason": "Ann is sick", "override": true}), http.StatusForbidden, "override_not_allowed")
	})
	t.Run("AC-40/a Rule Override holder overrides the Block failure", func(t *testing.T) {
		done := decodeBody[reassignedBody](t, oliveC.mustDo(http.MethodPost, path+"/reassign",
			map[string]any{"personId": tr.dee.ID, "reason": "Ann is sick", "override": true}, http.StatusOK))
		if done.Shift.Holder == nil || done.Shift.Holder.ID != tr.dee.ID {
			t.Errorf("reassigned = %+v", done)
		}
		evs := tr.events(t, "shift.reassigned")
		if len(evs) != 1 || evs[0].ActorPersonID != olive.ID || evs[0].After["override"] != "true" || evs[0].After["reason"] != "Ann is sick" {
			t.Errorf("shift.reassigned events = %+v", evs)
		}
	})
}

// AC-32: a vacancy takes the minimum rank given, of the shift type's
// track.
func TestAC32QAAVacancyTakesTheMinimumRankGiven(t *testing.T) {
	tr := setUpTrading(t)
	senior := tr.track.Ranks[1].ID
	posted := decodeBody[postedBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/vacancies",
		map[string]string{"date": tr.month.Date(20), "shiftTypeId": tr.morning.ID, "minRankId": senior}, http.StatusCreated))
	if posted.Listing.State != "open" || posted.Shift.MinRankID != senior || posted.Shift.Holder != nil {
		t.Errorf("AC-32: posted = %+v, want an open vacancy at Senior RN", posted)
	}
	expectError(t, tr.approver.do(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/vacancies",
		map[string]string{"date": tr.month.Date(21)}), http.StatusBadRequest, "bad_request")
}

// AC-58: another organisation's approver finds none of this one's
// listings, shifts or units on the decision routes.
func TestAC58QADecisionRoutesStayInTheirOrganisation(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	other := setUpStaffed(t, newOrgFixture(t, tr.pool, nil))
	for _, c := range []struct {
		name, method, path string
		body               any
	}{
		{"a decision", http.MethodGet, "/api/v1/listings/" + l.ID + "/decision", nil},
		{"an approval", http.MethodPost, "/api/v1/listings/" + l.ID + "/approve", map[string]string{"requestId": cat.ID}},
		{"a rejection", http.MethodPost, "/api/v1/listings/" + l.ID + "/reject", map[string]string{"requestId": cat.ID}},
		{"a vacancy", http.MethodPost, "/api/v1/units/" + tr.ward.ID + "/vacancies",
			map[string]string{"date": tr.month.Date(20), "shiftTypeId": tr.morning.ID}},
		{"the candidates", http.MethodGet, "/api/v1/shifts/" + tr.annShift.ID + "/candidates", nil},
		{"a reassignment", http.MethodPost, "/api/v1/shifts/" + tr.annShift.ID + "/reassign",
			map[string]string{"personId": tr.dee.ID, "reason": "Ann is sick"}},
	} {
		t.Run("AC-58/"+c.name+" of another organisation is not found", func(t *testing.T) {
			expectError(t, other.admin.do(c.method, c.path, c.body), http.StatusNotFound, "not_found")
			expectError(t, other.approver.do(c.method, c.path, c.body), http.StatusNotFound, "not_found")
		})
	}
	t.Run("AC-58/another organisation's queue holds none of this one's trades", func(t *testing.T) {
		got := decodeBody[approvalsBody](t, other.admin.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
		if len(got.Approvals) != 0 {
			t.Errorf("approvals = %+v, want none", got.Approvals)
		}
	})
	if got, ok := tr.listing(t, l.ID); !ok || got.State != trade.Pending {
		t.Errorf("AC-58: listing = %+v, want still pending", got)
	}
}

// AC-58 (round 2): a request of another organisation named on this
// organisation's listing is not found, and the listing is left as it was.
func TestAC58QAAnotherOrganisationsRequestIsNotFoundOnADecision(t *testing.T) {
	tr := setUpTrading(t)
	l, _ := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	other := setUpTrading(t)
	_, foreign := other.listed(t, other.annC, other.annShift.ID, other.catC)
	for _, action := range []string{"approve", "reject"} {
		t.Run("AC-58/"+action+" naming another organisation's request is not found", func(t *testing.T) {
			expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/"+action,
				map[string]string{"requestId": foreign.ID}), http.StatusNotFound, "not_found")
		})
	}
	if got, ok := tr.listing(t, l.ID); !ok || got.State != trade.Pending {
		t.Errorf("AC-58: listing = %+v, want still pending", got)
	}
	if got, ok := other.listing(t, foreign.ListingID); !ok || got.State != trade.Pending {
		t.Errorf("AC-58: the other organisation's listing = %+v, want still pending", got)
	}
}
