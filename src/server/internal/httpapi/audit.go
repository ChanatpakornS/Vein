package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// auditPage is how many events one page of the audit viewer shows.
const auditPage = 50

// auditEventBody is an audit event as the viewer shows it (AC-50).
type auditEventBody struct {
	ID     string          `json:"id"`
	At     time.Time       `json:"at"`
	Actor  auditActorBody  `json:"actor"`
	Action string          `json:"action"`
	Target auditTargetBody `json:"target"`
	// UnitID and UnitName are the unit whose subtree the event concerns;
	// absent for the whole organisation.
	UnitID   string            `json:"unitId,omitempty"`
	UnitName string            `json:"unitName,omitempty"`
	Before   map[string]string `json:"before"`
	After    map[string]string `json:"after"`
}

// auditActorBody is who acted: a person, by their name as it was, the
// operator, or Vein itself.
type auditActorBody struct {
	Kind audit.ActorKind `json:"kind"`
	Name string          `json:"name"`
}

// auditTargetBody is what changed, named as it was.
type auditTargetBody struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	Label string `json:"label"`
}

// auditEventsBody is a page of events, newest first, and whether older
// ones follow: ?before= the last one's ID reads them.
type auditEventsBody struct {
	Events []auditEventBody `json:"events"`
	More   bool             `json:"more"`
}

// listAuditEvents answers the audit log the caller may read (AC-50): the
// events of every unit where they hold audit.view, and of the units below
// it, and, for someone who holds it at the root, such as an Org Admin,
// the events of the whole organisation too. ?unit= narrows it to one unit
// and the units below, which needs audit.view there. ?from= and ?to=,
// YYYY-MM-DD in the organisation's time zone, inclusive, at most 42 days;
// ?to= defaults to today and ?from= to six days before ?to=. ?action= is
// one action or the family it begins, such as listing; ?before= an
// event's ID, the next page; one the caller cannot read reads as no page.
// A malformed action or event ID is 400 bad_request; a bad range, 422.
func listAuditEvents(c *call) (int, any, error) {
	q := c.r.URL.Query()
	// unit is the one normalised form of ?unit=: the tree holds IDs in
	// lower case, as PostgreSQL writes them, and every comparison below is
	// against it.
	unit := strings.ToLower(q.Get("unit"))
	var err error
	if unit != "" {
		err = c.authorize(unit)
	} else {
		err = c.authorizeAnywhere()
	}
	if err != nil {
		return 0, nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	from, to := q.Get("from"), q.Get("to")
	if to == "" {
		to = c.now.In(loc).Format(time.DateOnly)
	}
	if from == "" {
		// A malformed to leaves from empty, and CheckRange refuses it.
		if last, err := roster.ParseDate(to); err == nil {
			from = last.AddDate(0, 0, -6).Format(time.DateOnly)
		}
	}
	if err := roster.CheckRange(from, to); err != nil {
		return 0, nil, err
	}
	first, _ := roster.ParseDate(from) // checked above
	last, _ := roster.ParseDate(to)
	// Units lists parents before their children, so one pass finds the
	// subtree of ?unit=, and audit.view is only asked of the units in it.
	inSubtree := map[string]bool{}
	var units []string
	unscoped := false
	for _, u := range tree.Units() {
		if unit != "" && u.ID != unit && !inSubtree[u.ParentID] {
			continue
		}
		inSubtree[u.ID] = true
		ok, err := c.grants.Allows(tree, rbac.ViewAudit, u.ID)
		if err != nil {
			return 0, nil, err
		}
		if ok {
			units = append(units, u.ID)
			// Organisation-wide events are read only by someone who holds
			// audit.view at the root, and only when the root is in reach.
			unscoped = unscoped || u.ID == tree.Root().ID
		}
	}
	entries, err := audit.List(c.ctx, c.tx, audit.Query{
		Units:    units,
		Unscoped: unscoped,
		From:     time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc),
		To:       time.Date(last.Year(), last.Month(), last.Day()+1, 0, 0, 0, 0, loc),
		Action:   q.Get("action"),
		Before:   q.Get("before"),
		Limit:    auditPage + 1,
	})
	if err != nil {
		return 0, nil, err
	}
	b := auditEventsBody{Events: make([]auditEventBody, 0, min(len(entries), auditPage)), More: len(entries) > auditPage}
	for _, e := range entries[:min(len(entries), auditPage)] {
		eb := auditEventBody{ID: e.ID, At: e.At.In(loc), Actor: auditActorBody{Kind: e.ActorKind, Name: e.ActorName},
			Action: e.Action, Target: auditTargetBody{Type: e.TargetType, ID: e.TargetID, Label: e.TargetLabel},
			UnitID: e.UnitID, Before: e.Before, After: e.After}
		if u, ok := tree.Unit(e.UnitID); ok {
			eb.UnitName = u.Name
		}
		b.Events = append(b.Events, eb)
	}
	return http.StatusOK, b, nil
}
