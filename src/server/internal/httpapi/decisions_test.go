package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// listed releases holder's shift over the API, has requester request it
// and the holder pick it, and returns the listing and the request.
func (tr trading) listed(t *testing.T, holder *client, shiftID string, requester *client) (listingBody, requestBody) {
	t.Helper()
	l := decodeBody[listingBody](t, holder.mustDo(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]any{},
		http.StatusCreated))
	made := decodeBody[madeRequestBody](t, requester.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil,
		http.StatusCreated))
	holder.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": made.Request.ID}, http.StatusOK)
	return l, made.Request
}

// approverAt adds a person at home in Ward 5A holding each of roles at
// unit unitID, and returns them.
func (tr trading) approverAt(t *testing.T, staffID, name, unitID string, roles ...rbac.BuiltinRole) people.Person {
	t.Helper()
	p := tr.addPerson(t, staffID, name, tr.ward.ID)
	for _, r := range roles {
		tr.assign(t, p.ID, unitID, rbac.RoleRef{Builtin: r})
	}
	return p
}

// unit commits a unit named name under the root and returns it.
func (tr trading) unit(t *testing.T, name string) org.Unit {
	t.Helper()
	var u org.Unit
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		var err error
		u, err = org.AddUnit(context.Background(), tx, tr.org.RootUnitID, name)
		return err
	})
	return u
}

// toCutoff moves the clock to 20:00 on the 9th in Bangkok: Ann's morning
// on the 10th is inside its 24-hour cutoff.
func (tr trading) toCutoff(t *testing.T) {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	tr.clock.advance(time.Date(tr.month.Year, tr.month.Month, 9, 20, 0, 0, 0, loc).Sub(tr.clock.Now()))
}

// AC-33 to AC-39 over the API: the approvals queue, the decision, an
// approval and a rejection.
func TestAC33AC39DecideTradesOverTheAPI(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	t.Run("AC-33/the pending trade is in Surgery's approver's queue", func(t *testing.T) {
		got := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
		if len(got.Approvals) != 1 || got.Approvals[0].Listing.ID != l.ID || got.Approvals[0].Picked == nil ||
			got.Approvals[0].Picked.Name != "Cat" || got.Approvals[0].Shift.Holder == nil || got.Approvals[0].Shift.Holder.Name != "Ann" {
			t.Errorf("approvals = %+v", got.Approvals)
		}
		expectError(t, tr.annC.do(http.MethodGet, "/api/v1/approvals", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-33/the Org Admin, not routed while Surgery has an approver, has nothing to decide", func(t *testing.T) {
		got := decodeBody[approvalsBody](t, tr.admin.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
		if len(got.Approvals) != 0 {
			t.Errorf("admin's approvals = %+v, want none", got.Approvals)
		}
	})
	t.Run("AC-36/the decision shows the picked request rechecked", func(t *testing.T) {
		got := decodeBody[decisionBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil, http.StatusOK))
		if len(got.Requests) != 1 || got.Requests[0].ID != cat.ID || got.Requests[0].Report == nil ||
			got.Requests[0].Report.Outcome != "pass" || got.MayOverride || got.CutoffAt.IsZero() {
			t.Errorf("decision = %+v", got)
		}
	})
	t.Run("AC-36/an approval names its request", func(t *testing.T) {
		expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", map[string]string{}),
			http.StatusBadRequest, "bad_request")
	})
	t.Run("AC-36/the approver approves: Cat holds the shift", func(t *testing.T) {
		got := decodeBody[pickedBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
			map[string]string{"requestId": cat.ID}, http.StatusOK))
		if got.Listing.State != "approved" {
			t.Errorf("approve = %+v", got)
		}
		shift := decodeBody[veinDetailBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID, nil, http.StatusOK))
		if shift.Holder == nil || shift.Holder.ID != tr.cat.ID || shift.Status != veinTraded {
			t.Errorf("shift = %+v, want Cat's, traded", shift.veinBody)
		}
	})
	t.Run("AC-52/a second approval finds it decided", func(t *testing.T) {
		expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", map[string]string{"requestId": cat.ID}),
			http.StatusConflict, "already_decided")
	})
	second, dee := tr.listed(t, tr.catC, tr.catShift.ID, tr.deeC)
	t.Run("AC-39/the approver rejects with a reason, and Dee cannot ask again", func(t *testing.T) {
		got := decodeBody[listingBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+second.ID+"/reject",
			map[string]string{"requestId": dee.ID, "reason": "Dee is needed in Surgery"}, http.StatusOK))
		if got.State != "open" {
			t.Errorf("reject = %+v", got)
		}
		expectError(t, tr.deeC.do(http.MethodPost, "/api/v1/listings/"+second.ID+"/requests", nil), http.StatusConflict, "rejected_before")
	})
}

// AC-33 and AC-34 at the handler: only an approver the trade is routed to
// decides it, and a party to it answers approver_conflict.
func TestAC33AC34OnlyARoutedApproverDecides(t *testing.T) {
	tr := setUpTrading(t)
	// Ann approves at Ward 5A, the shift's own unit, but holds the shift:
	// the trade goes past her to Surgery.
	tr.assign(t, tr.ann.ID, tr.ward.ID, rbac.RoleRef{Builtin: rbac.Approver})
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	approve := map[string]string{"requestId": cat.ID}
	t.Run("AC-34/the holder, an approver at the shift's unit, cannot decide", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil), http.StatusForbidden, "approver_conflict")
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", approve), http.StatusForbidden,
			"approver_conflict")
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/reject", approve), http.StatusForbidden,
			"approver_conflict")
		got := decodeBody[approvalsBody](t, tr.annC.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
		if len(got.Approvals) != 0 {
			t.Errorf("Ann's approvals = %+v, want none", got.Approvals)
		}
	})
	t.Run("AC-33/an Org Admin the trade is not routed to cannot decide it", func(t *testing.T) {
		expectError(t, tr.admin.do(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil), http.StatusForbidden, "forbidden")
		expectError(t, tr.admin.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", approve), http.StatusForbidden, "forbidden")
		expectError(t, tr.admin.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/reject", approve), http.StatusForbidden, "forbidden")
	})
	// Wanda approves at Ward 5A and is no party: the trade is hers now, not
	// Surgery's.
	wanda := tr.approverAt(t, "P0010", "Wanda", tr.ward.ID, rbac.Approver)
	wandaC := tr.signedIn(t, wanda)
	t.Run("AC-33/an approver above the nearest level cannot decide it", func(t *testing.T) {
		expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", approve), http.StatusForbidden, "forbidden")
		got := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
		if len(got.Approvals) != 0 {
			t.Errorf("Surgery's approvals = %+v, want none", got.Approvals)
		}
	})
	t.Run("AC-33/the nearest approver decides it", func(t *testing.T) {
		got := decodeBody[pickedBody](t, wandaC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", approve, http.StatusOK))
		if got.Listing.State != "approved" {
			t.Errorf("approve = %+v", got)
		}
	})
	t.Run("AC-58/an approver of another unit cannot see the listing's decision", func(t *testing.T) {
		far := tr.unit(t, "Cardiology")
		maxC := tr.signedIn(t, tr.approverAt(t, "P0011", "Max", far.ID, rbac.Approver))
		expectError(t, maxC.do(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil), http.StatusForbidden, "forbidden")
	})
}

// AC-33 at the handler: an approver whose deactivation committed after
// their grants were read does not decide.
func TestAC33AnInactiveApproverDoesNotDecide(t *testing.T) {
	tr := setUpTrading(t)
	wanda := tr.approverAt(t, "P0010", "Wanda", tr.ward.ID, rbac.Approver)
	ctx := context.Background()
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		grants, err := rbac.GrantsOf(ctx, tx, wanda.ID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE persons SET active = false WHERE id = $1`, wanda.ID); err != nil {
			return err
		}
		s, err := roster.GetShift(ctx, tx, tr.annShift.ID)
		if err != nil {
			return err
		}
		c := &call{ctx: ctx, tx: tx, route: &route{access: permitted, perm: rbac.ApproveTrade},
			principal: auth.Principal{PersonID: wanda.ID}, grants: grants}
		if err := c.mayDecide(s, ""); !errors.Is(err, errPersonInactive) {
			return fmt.Errorf("mayDecide = %v, want person_inactive", err)
		}
		return nil
	})
}

// AC-37 at the handler: only "Approve with override" is open on an
// Override failure, and only to a holder of Rule Override at the shift's
// unit, with a reason. Each refusal carries the report.
func TestAC37OnlyARuleOverrideHolderOverrides(t *testing.T) {
	tr := setUpTrading(t)
	// One hour's duty at most: Cat's eight-hour morning fails it.
	tr.setRule(t, rules.Duty, rules.Setting{Severity: rules.Override, Limit: 60})
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	path := "/api/v1/listings/" + l.ID
	t.Run("AC-37/the decision says the approver may not override", func(t *testing.T) {
		got := decodeBody[decisionBody](t, tr.approver.mustDo(http.MethodGet, path+"/decision", nil, http.StatusOK))
		if got.MayOverride || len(got.Requests) != 1 || got.Requests[0].Report == nil || got.Requests[0].Report.Outcome != "override" {
			t.Errorf("decision = %+v", got)
		}
	})
	t.Run("AC-37/an approval without override answers override_required with the report", func(t *testing.T) {
		e := expectError(t, tr.approver.do(http.MethodPost, path+"/approve", map[string]string{"requestId": cat.ID}),
			http.StatusConflict, "override_required")
		if r := reportIn(t, e); r.Outcome != "override" {
			t.Errorf("report = %+v", r)
		}
	})
	t.Run("AC-37/an override without Rule Override answers override_not_allowed with the report", func(t *testing.T) {
		e := expectError(t, tr.approver.do(http.MethodPost, path+"/approve",
			map[string]any{"requestId": cat.ID, "override": true, "reason": "Short-staffed"}), http.StatusForbidden, "override_not_allowed")
		if r := reportIn(t, e); r.Outcome != "override" {
			t.Errorf("report = %+v", r)
		}
	})
	t.Run("AC-37/Rule Override at another unit does not count", func(t *testing.T) {
		far := tr.unit(t, "Cardiology")
		approverID := tr.personByStaffID(t, "P0001").ID
		tr.assign(t, approverID, far.ID, rbac.RoleRef{Builtin: rbac.RuleOverride})
		expectError(t, tr.approver.do(http.MethodPost, path+"/approve",
			map[string]any{"requestId": cat.ID, "override": true, "reason": "Short-staffed"}), http.StatusForbidden, "override_not_allowed")
	})
	olive := tr.signedIn(t, tr.approverAt(t, "P0012", "Olive", tr.surgery.ID, rbac.Approver, rbac.RuleOverride))
	t.Run("AC-37/a Rule Override holder may override, with a reason", func(t *testing.T) {
		got := decodeBody[decisionBody](t, olive.mustDo(http.MethodGet, path+"/decision", nil, http.StatusOK))
		if !got.MayOverride {
			t.Errorf("decision = %+v, want mayOverride", got)
		}
		e := expectError(t, olive.do(http.MethodPost, path+"/approve", map[string]any{"requestId": cat.ID, "override": true}),
			http.StatusUnprocessableEntity, "reason_required")
		if r := reportIn(t, e); r.Outcome != "override" {
			t.Errorf("report = %+v", r)
		}
		done := decodeBody[pickedBody](t, olive.mustDo(http.MethodPost, path+"/approve",
			map[string]any{"requestId": cat.ID, "override": true, "reason": "Short-staffed"}, http.StatusOK))
		if done.Listing.State != "approved" || done.Report.Outcome != "override" {
			t.Errorf("approve = %+v", done)
		}
	})
}

// AC-32, AC-40 and AC-55 over the API: a vacancy posted and approved, a
// decision after the cutoff, and an emergency reassignment.
func TestAC32AC40AC55VacanciesExpiryAndReassignmentOverTheAPI(t *testing.T) {
	tr := setUpTrading(t)
	late := tr.addShift(t, tr.ann, tr.morning, 25)
	t.Run("AC-32/the approver posts a vacancy, and approving a request fills it", func(t *testing.T) {
		posted := decodeBody[postedBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/vacancies",
			map[string]string{"date": tr.month.Date(20), "shiftTypeId": tr.morning.ID}, http.StatusCreated))
		if posted.Listing.Kind != "vacancy" || posted.Shift.Status != veinVacancy || posted.Shift.MinRankID != tr.track.Ranks[0].ID {
			t.Fatalf("posted = %+v", posted)
		}
		made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+posted.Listing.ID+"/requests", nil,
			http.StatusCreated))
		queue := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
		if len(queue.Approvals) != 1 || queue.Approvals[0].Listing.ID != posted.Listing.ID || queue.Approvals[0].Requests != 1 ||
			queue.Approvals[0].Picked != nil {
			t.Errorf("approvals = %+v, want the vacancy with one request", queue.Approvals)
		}
		tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+posted.Listing.ID+"/approve",
			map[string]string{"requestId": made.Request.ID}, http.StatusOK)
		shift := decodeBody[veinDetailBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/shifts/"+posted.Shift.ID, nil, http.StatusOK))
		if shift.Holder == nil || shift.Holder.ID != tr.cat.ID {
			t.Errorf("vacancy = %+v, want Cat's", shift.veinBody)
		}
	})
	t.Run("AC-32/a staff member cannot post a vacancy", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/vacancies",
			map[string]string{"date": tr.month.Date(21), "shiftTypeId": tr.morning.ID}), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-32/a month whose roster is not published takes no vacancy", func(t *testing.T) {
		expectError(t, tr.approver.do(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/vacancies",
			map[string]string{"date": tr.month.Next().Date(3), "shiftTypeId": tr.morning.ID}), http.StatusConflict, "roster_not_published")
	})
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.toCutoff(t)
	// Sessions do not last five weeks: a second approver at Surgery signs
	// in now.
	paula := tr.addPerson(t, "P0009", "Paula", tr.ward.ID)
	tr.assign(t, paula.ID, tr.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
	approver := tr.signedIn(t, paula)
	t.Run("AC-55/an approval after the cutoff fails as expired, and the listing expires", func(t *testing.T) {
		expectError(t, approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", map[string]string{"requestId": cat.ID}),
			http.StatusConflict, "expired")
		got := decodeBody[decisionBody](t, approver.mustDo(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil, http.StatusOK))
		if got.Listing.State != "expired" {
			t.Errorf("listing = %+v, want expired", got.Listing)
		}
	})
	t.Run("AC-40/inside the cutoff the approver reassigns the shift from the candidates", func(t *testing.T) {
		expectError(t, approver.do(http.MethodGet, "/api/v1/shifts/"+late.ID+"/candidates", nil), http.StatusConflict, "not_urgent")
		got := decodeBody[candidatesBody](t, approver.mustDo(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID+"/candidates", nil,
			http.StatusOK))
		found := false
		for _, c := range got.Candidates {
			if c.Person.ID == tr.dee.ID {
				found = c.Report.Outcome == "pass"
			}
			if c.Person.ID == tr.ann.ID || c.Person.ID == paula.ID {
				t.Errorf("%s, the holder or the approver, is a candidate", c.Person.Name)
			}
		}
		if !found {
			t.Errorf("candidates = %+v, want Dee with ✅", got.Candidates)
		}
		expectError(t, approver.do(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
			map[string]string{"personId": tr.dee.ID}), http.StatusUnprocessableEntity, "reason_required")
		done := decodeBody[reassignedBody](t, approver.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
			map[string]string{"personId": tr.dee.ID, "reason": "Ann is sick"}, http.StatusOK))
		if done.Shift.Holder == nil || done.Shift.Holder.ID != tr.dee.ID || done.Shift.Status != veinTraded {
			t.Errorf("reassigned = %+v", done)
		}
	})
}

// AC-55 for a rejection: past the cutoff it fails as expired, and the
// expiry is kept.
func TestAC55ARejectionAfterTheCutoffExpiresTheListing(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.toCutoff(t)
	approver := tr.signedIn(t, tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver))
	expectError(t, approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/reject", map[string]string{"requestId": cat.ID}),
		http.StatusConflict, "expired")
	if got, ok := tr.listing(t, l.ID); !ok || got.State != trade.Expired {
		t.Errorf("listing = %+v, want expired", got)
	}
}

// AC-40 at the handler: candidates and a reassignment need shift.reassign
// at the shift's unit, read before the body; a failing check needs Rule
// Override there; and each refusal of the checks carries the report.
func TestAC40ReassignmentChecksAuthorityAndOverride(t *testing.T) {
	tr := setUpTrading(t)
	tr.outsider(t)
	eveID := tr.personByStaffID(t, "N0009").ID
	// One hour's duty at most: an eight-hour morning fails it.
	tr.setRule(t, rules.Duty, rules.Setting{Severity: rules.Override, Limit: 60})
	far := tr.unit(t, "Cardiology")
	tr.toCutoff(t)
	paula := tr.signedIn(t, tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver))
	olive := tr.signedIn(t, tr.approverAt(t, "P0012", "Olive", tr.surgery.ID, rbac.Approver, rbac.RuleOverride))
	maxC := tr.signedIn(t, tr.approverAt(t, "P0011", "Max", far.ID, rbac.Approver, rbac.RuleOverride))
	path := "/api/v1/shifts/" + tr.annShift.ID
	t.Run("AC-40/an approver of another unit is refused before the body is read", func(t *testing.T) {
		expectError(t, maxC.do(http.MethodGet, path+"/candidates", nil), http.StatusForbidden, "forbidden")
		expectError(t, maxC.do(http.MethodPost, path+"/reassign", map[string]string{}), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-40/a reassignment names its person", func(t *testing.T) {
		expectError(t, paula.do(http.MethodPost, path+"/reassign", map[string]string{"reason": "Ann is sick"}),
			http.StatusBadRequest, "bad_request")
	})
	t.Run("AC-40/the candidates say who may override", func(t *testing.T) {
		if got := decodeBody[candidatesBody](t, paula.mustDo(http.MethodGet, path+"/candidates", nil, http.StatusOK)); got.MayOverride {
			t.Errorf("Paula's candidates = %+v, want no mayOverride", got)
		}
		if got := decodeBody[candidatesBody](t, olive.mustDo(http.MethodGet, path+"/candidates", nil, http.StatusOK)); !got.MayOverride {
			t.Errorf("Olive's candidates = %+v, want mayOverride", got)
		}
	})
	t.Run("AC-40/a failing check needs override, with the report", func(t *testing.T) {
		e := expectError(t, paula.do(http.MethodPost, path+"/reassign", map[string]string{"personId": tr.dee.ID, "reason": "Ann is sick"}),
			http.StatusConflict, "override_required")
		if r := reportIn(t, e); r.Outcome != "override" {
			t.Errorf("report = %+v", r)
		}
	})
	t.Run("AC-40/an override needs Rule Override, with the report", func(t *testing.T) {
		e := expectError(t, paula.do(http.MethodPost, path+"/reassign",
			map[string]any{"personId": tr.dee.ID, "reason": "Ann is sick", "override": true}), http.StatusForbidden, "override_not_allowed")
		if r := reportIn(t, e); r.Outcome != "override" {
			t.Errorf("report = %+v", r)
		}
	})
	t.Run("AC-40/a person out of reach answers not_eligible, with the report", func(t *testing.T) {
		e := expectError(t, olive.do(http.MethodPost, path+"/reassign",
			map[string]any{"personId": eveID, "reason": "Ann is sick", "override": true}), http.StatusConflict, "not_eligible")
		if r := reportIn(t, e); len(r.Results) == 0 {
			t.Errorf("report = %+v, want results", r)
		}
	})
	t.Run("AC-40/a Rule Override holder reassigns with override", func(t *testing.T) {
		done := decodeBody[reassignedBody](t, olive.mustDo(http.MethodPost, path+"/reassign",
			map[string]any{"personId": tr.dee.ID, "reason": "Ann is sick", "override": true}, http.StatusOK))
		if done.Shift.Holder == nil || done.Shift.Holder.ID != tr.dee.ID || done.Report.Outcome != "override" {
			t.Errorf("reassigned = %+v", done)
		}
	})
	t.Run("AC-40/a started shift is not reassigned", func(t *testing.T) {
		tr.clock.advance(13 * time.Hour)
		expectError(t, olive.do(http.MethodGet, path+"/candidates", nil), http.StatusConflict, "shift_started")
	})
}

// Every refusal the decision routes can meet answers with its own status
// and code, never as an internal error.
func TestDecisionRefusalsAnswerWithTheirCodes(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{trade.ErrConflict, http.StatusForbidden, "approver_conflict"},
		{trade.ErrExpired, http.StatusConflict, "expired"},
		{trade.ErrOverrideRequired, http.StatusConflict, "override_required"},
		{trade.ErrOverrideNotAllowed, http.StatusForbidden, "override_not_allowed"},
		{trade.ErrNotPublished, http.StatusConflict, "roster_not_published"},
		{trade.ErrTypeElsewhere, http.StatusUnprocessableEntity, "shift_type_not_here"},
		{trade.ErrNotUrgent, http.StatusConflict, "not_urgent"},
		{trade.ErrStarted, http.StatusConflict, "shift_started"},
		{trade.ErrOwnShift, http.StatusConflict, "own_shift"},
		{trade.ErrInactive, http.StatusConflict, "person_inactive"},
		{trade.ErrNotEligible, http.StatusConflict, "not_eligible"},
		{trade.ErrBlocked, http.StatusConflict, "trade_blocked"},
		{trade.ErrAlreadyDecided, http.StatusConflict, "already_decided"},
		{trade.ErrWrongKind, http.StatusConflict, "wrong_kind"},
		{trade.ErrReasonRequired, http.StatusUnprocessableEntity, "reason_required"},
		{trade.ErrInvalidReason, http.StatusUnprocessableEntity, "reason_invalid"},
		{trade.ErrCutoffPassed, http.StatusConflict, "cutoff_passed"},
		{roster.ErrRankNotInTrack, http.StatusUnprocessableEntity, "rank_not_in_track"},
		{roster.ErrInvalidDate, http.StatusUnprocessableEntity, "date_invalid"},
	} {
		t.Run(c.code, func(t *testing.T) {
			ae, known := toAPIError(fmt.Errorf("wrapped: %w", c.err))
			if !known || ae.status != c.status || ae.code != c.code {
				t.Errorf("toAPIError = %d %s (known %v), want %d %s", ae.status, ae.code, known, c.status, c.code)
			}
		})
	}
}

// trade.KeepsWrites, which approveListing keeps writes by, and
// keepsRejection: a refused approval keeps what its recheck or expiry
// wrote, and only then; a refused rejection keeps only an expiry.
func TestDecisionsKeepWritesOnlyAfterTheRefusalsThatCarryThem(t *testing.T) {
	for _, c := range []struct {
		err             error
		approve, reject bool
	}{
		{trade.ErrExpired, true, true},
		{trade.ErrNotEligible, true, false},
		{trade.ErrBlocked, true, false},
		{trade.ErrOverrideRequired, true, false},
		{trade.ErrOverrideNotAllowed, true, false},
		{trade.ErrReasonRequired, true, false},
		{trade.ErrAlreadyDecided, false, false},
		{trade.ErrConflict, false, false},
		{trade.ErrInvalidReason, false, false},
		{trade.ErrWrongKind, false, false},
		{errors.New("database"), false, false},
	} {
		t.Run(c.err.Error(), func(t *testing.T) {
			err := fmt.Errorf("wrapped: %w", c.err)
			if got := trade.KeepsWrites(err); got != c.approve {
				t.Errorf("KeepsWrites = %v, want %v", got, c.approve)
			}
			if got := keepsRejection(err); got != c.reject {
				t.Errorf("keepsRejection = %v, want %v", got, c.reject)
			}
		})
	}
}

// AC-38 over the API: a check failing at Block, set after the pick, shows
// in the decision and refuses the approval, with the report.
func TestAC38ABlockRefusesTheApprovalWithTheReport(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	// One hour's duty at most: Cat's eight-hour morning fails it.
	tr.setRule(t, rules.Duty, rules.Setting{Severity: rules.Block, Limit: 60})
	got := decodeBody[decisionBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil, http.StatusOK))
	if len(got.Requests) != 1 || got.Requests[0].Report == nil || got.Requests[0].Report.Outcome != "block" {
		t.Errorf("AC-38: decision = %+v, want Cat's request blocked", got)
	}
	e := expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
		map[string]any{"requestId": cat.ID, "override": true, "reason": "Short-staffed"}), http.StatusConflict, "trade_blocked")
	if r := reportIn(t, e); r.Outcome != "block" {
		t.Errorf("AC-38: report = %+v, want block", r)
	}
}
