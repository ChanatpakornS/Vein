package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// eligibilityOf returns AC-22 checks 1 to 3 for personID and shiftID, as
// eligibility.Evaluate judges them from what is committed.
func (tr trading) eligibilityOf(t *testing.T, personID, shiftID string) eligibility.Result {
	t.Helper()
	var res eligibility.Result
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		p, err := people.Get(ctx, tx, personID)
		if err != nil {
			return err
		}
		s, err := roster.GetShift(ctx, tx, shiftID)
		if err != nil {
			return err
		}
		var minRank int
		if err := tx.QueryRow(ctx, "SELECT level FROM ranks WHERE id = $1", s.MinRankID).Scan(&minRank); err != nil {
			return err
		}
		res, err = eligibility.Evaluate(tree,
			eligibility.Person{TrackID: p.TrackID, RankLevel: p.RankLevel, UnitIDs: p.UnitIDs()},
			eligibility.Shift{UnitID: s.UnitID, TrackID: s.TrackID, MinRankLevel: minRank})
		return err
	})
	return res
}

// failuresIn returns report's failing results.
func failuresIn(report reportBody) []ruleResultBody {
	var out []ruleResultBody
	for _, r := range report.Results {
		if !r.Passed {
			out = append(out, r)
		}
	}
	return out
}

// eligibilityPassed reports whether report carries AC-22's checks 1 to 3
// as one passing eligibility result.
func eligibilityPassed(report reportBody) bool {
	for _, r := range report.Results {
		if r.Rule == rules.Eligibility {
			return r.Passed
		}
	}
	return false
}

// AC-22 check 4 at booking: Cat, a Ward 5A RN, passes checks 1 to 3 for
// Ann's listed Ward 5A morning, and her night before it makes 20 hours'
// duty, over the 12 the duty rule allows. That one rule failure decides
// her request: at Block it is refused; at Override or Warn it is made.
func TestAC22RuleChecksGateBooking(t *testing.T) {
	for _, tc := range []struct {
		name     string
		severity rules.Severity
		outcome  rules.Outcome
		status   int
	}{
		{"AC-22/a rule failing at Block alone refuses the request", rules.Block, rules.Blocked, http.StatusConflict},
		{"AC-22/the same failure at Override does not refuse it", rules.Override, rules.NeedOverride, http.StatusCreated},
		{"AC-22/the same failure at Warn does not refuse it", rules.Warn, rules.Warned, http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := setUpTrading(t)
			tr.addShift(t, tr.cat, tr.night, 9)
			tr.setRule(t, rules.Duty, rules.Setting{Severity: tc.severity, Limit: 720})
			l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
				map[string]any{}, http.StatusCreated))

			if res := tr.eligibilityOf(t, tr.cat.ID, tr.annShift.ID); !res.Allowed {
				t.Fatalf("checks 1 to 3 = %+v, want Cat allowed", res)
			}
			panel := tradeOf(t, tr.catC, tr.annShift.ID)
			if panel.MyReport == nil || !eligibilityPassed(*panel.MyReport) {
				t.Fatalf("Cat's report = %+v, want eligibility passing", panel.MyReport)
			}
			if panel.CanRequest != (tc.severity != rules.Block) {
				t.Errorf("canRequest = %v at %s", panel.CanRequest, tc.severity)
			}

			path := "/api/v1/listings/" + l.ID + "/requests"
			var report reportBody
			if tc.status == http.StatusConflict {
				report = reportIn(t, expectError(t, tr.catC.do(http.MethodPost, path, nil), http.StatusConflict, "trade_blocked"))
			} else {
				made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, path, nil, tc.status))
				if made.Request.ID == "" || made.Request.State != trade.RequestActive {
					t.Errorf("request = %+v, want an active request", made.Request)
				}
				report = made.Report
			}
			if !eligibilityPassed(report) {
				t.Errorf("report = %+v, want eligibility passing", report)
			}
			failed := failuresIn(report)
			if len(failed) != 1 || failed[0].Rule != rules.Duty || failed[0].Severity != tc.severity ||
				failed[0].Limit != "720" || failed[0].Actual != "1200" {
				t.Errorf("failures = %+v, want only duty failing at %s, 1200 of 720 minutes", failed, tc.severity)
			}
			if report.Outcome != tc.outcome {
				t.Errorf("outcome = %q, want %q", report.Outcome, tc.outcome)
			}
		})
	}
}
