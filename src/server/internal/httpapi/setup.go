package httpapi

import (
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// setupStepBody is one step of the setup checklist (AC-07).
type setupStepBody struct {
	Step   string     `json:"step"`
	Done   bool       `json:"done"`
	DoneAt *time.Time `json:"doneAt,omitempty"`
}

type setupBody struct {
	Steps []setupStepBody `json:"steps"`
}

type stepChangeBody struct {
	Done *bool `json:"done"`
}

// checklist returns the body for the organisation's setup checklist.
func (c *call) checklist() (setupBody, error) {
	steps, err := org.Checklist(c.ctx, c.tx)
	if err != nil {
		return setupBody{}, err
	}
	b := setupBody{Steps: make([]setupStepBody, len(steps))}
	for i, s := range steps {
		b.Steps[i] = setupStepBody{Step: s.Name, Done: s.DoneAt != nil}
		if s.DoneAt != nil {
			at := s.DoneAt.UTC()
			b.Steps[i].DoneAt = &at
		}
	}
	return b, nil
}

func getSetup(c *call) (int, any, error) {
	if _, err := c.authorizeRoot(); err != nil {
		return 0, nil, err
	}
	b, err := c.checklist()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// markSetupStep marks a step of the checklist done, or reopens it (AC-07).
func markSetupStep(c *call) (int, any, error) {
	in := c.body.(*stepChangeBody)
	if in.Done == nil {
		return 0, nil, errBadRequest
	}
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	step := c.r.PathValue("step")
	changed, err := org.MarkStep(c.ctx, c.tx, step, *in.Done, c.now)
	if err != nil {
		return 0, nil, err
	}
	if changed {
		action := "org.setup_step_reopened"
		if *in.Done {
			action = "org.setup_step_done"
		}
		if err := c.record(audit.Event{Action: action, TargetType: "org", TargetID: c.orgID,
			TargetLabel: c.tree.Root().Name, ScopeUnitID: root, After: map[string]string{"step": step}}); err != nil {
			return 0, nil, err
		}
	}
	b, err := c.checklist()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}
