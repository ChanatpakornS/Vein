package httpapi

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// maxImportBytes bounds an import's whole body, the JSON envelope with the
// .xlsx in base64, which grows it by a third: a file of just under 3 MiB,
// far more than 5,000 people take.
const maxImportBytes = 4 << 20

type importBody struct {
	// File is the .xlsx file, in base64.
	File []byte `json:"file"`

	// rows are the file's rows, and readErr why they could not be read, as
	// prepare left them.
	rows    []staffimport.Row
	readErr error
}

// prepare reads the file before the transaction begins, so that a large
// workbook holds no database connection while it is read. Its outcome waits
// for the handler, which reports it only once the caller is authorised.
func (b *importBody) prepare() {
	b.rows, b.readErr = staffimport.Read(bytes.NewReader(b.File))
	b.File = nil
}

type importResultBody struct {
	Created   int `json:"created"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
}

// maxProblems is the most problems an import answers with; the count says
// how many there were.
const maxProblems = 200

// importPeople imports a staff list (AC-05): each row creates or updates
// one person, with exactly one home membership, or the whole list is
// refused with every row's problems. The caller needs people.manage at the
// home unit of everyone the list creates or changes, before and after.
func importPeople(c *call) (int, any, error) {
	in := c.body.(*importBody)
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	if in.readErr != nil {
		return 0, nil, in.readErr
	}
	// The rows are matched to the tree the import is authorised against,
	// so no concurrent edit may change it before the import commits.
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	tracks, err := track.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	list, problems := staffimport.Resolve(in.rows, tracks, tree)
	if len(problems) > 0 {
		return 0, nil, importInvalid(problems)
	}
	im, err := people.PlanImport(c.ctx, c.tx, list)
	if err != nil {
		return 0, nil, err
	}
	for _, p := range im.Created {
		if err := c.authorize(p.HomeUnitID); err != nil {
			return 0, nil, err
		}
	}
	for _, u := range im.Updated {
		if err := c.authorize(u.Before.HomeUnitID); err != nil {
			return 0, nil, err
		}
		if err := c.authorize(u.After.HomeUnitID); err != nil {
			return 0, nil, err
		}
	}
	created, err := people.ApplyImport(c.ctx, c.tx, im)
	if err != nil {
		return 0, nil, err
	}
	events := make([]audit.Event, 0, len(created)+2*len(im.Updated))
	for i, p := range im.Created {
		events = append(events, audit.Event{Action: "person.created", TargetType: "person", TargetID: created[i],
			TargetLabel: p.Name, ScopeUnitID: p.HomeUnitID, After: personValues(p)})
	}
	for _, u := range im.Updated {
		ev := audit.Event{Action: "person.updated", TargetType: "person", TargetID: u.ID,
			TargetLabel: u.After.Name, ScopeUnitID: u.After.HomeUnitID, Before: personValues(u.Before), After: personValues(u.After)}
		events = append(events, ev)
		// A move is recorded under the old home unit too, so its subtree
		// sees the person leave.
		if u.Before.HomeUnitID != u.After.HomeUnitID {
			ev.ScopeUnitID = u.Before.HomeUnitID
			events = append(events, ev)
		}
	}
	if err := audit.RecordAll(c.ctx, c.tx, audit.Person(c.principal.PersonID), events); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, importResultBody{Created: len(im.Created), Updated: len(im.Updated), Unchanged: im.Unchanged}, nil
}

// importInvalid is the refusal of a list with problems: the first
// maxProblems of them, and how many there were.
func importInvalid(problems []staffimport.Problem) *apiError {
	shown := problems[:min(len(problems), maxProblems)]
	return &apiError{status: http.StatusUnprocessableEntity, code: "import_invalid",
		params: map[string]any{"count": len(problems), "problems": shown}}
}

// personValues are a person's imported fields as an audit event's flat
// values.
func personValues(p people.NewPerson) map[string]string {
	return map[string]string{"staffId": p.StaffID, "name": p.Name, "trackId": p.TrackID, "rankId": p.RankID,
		"homeUnitId": p.HomeUnitID}
}

// personListBody is a person as the people screen shows them.
type personListBody struct {
	ID               string   `json:"id"`
	StaffID          string   `json:"staffId"`
	Name             string   `json:"name"`
	TrackID          string   `json:"trackId"`
	RankID           string   `json:"rankId"`
	HomeUnitID       string   `json:"homeUnitId"`
	SecondaryUnitIDs []string `json:"secondaryUnitIds"`
	Active           bool     `json:"active"`
	// Erased reports that the person's data was erased (AC-61).
	Erased bool `json:"erased"`
}

func personListOf(p people.Person) personListBody {
	secondary := p.SecondaryUnitIDs
	if secondary == nil {
		secondary = []string{}
	}
	return personListBody{ID: p.ID, StaffID: p.StaffID, Name: p.Name, TrackID: p.TrackID, RankID: p.RankID,
		HomeUnitID: p.HomeUnitID, SecondaryUnitIDs: secondary, Active: p.Active, Erased: p.Erased}
}

// peopleBody is a page of the people list, by staff ID (AC-73): Next,
// when more follow, is the cursor ?after= takes to read them.
type peopleBody struct {
	People []personListBody `json:"people"`
	Next   string           `json:"next,omitempty"`
}

// listPeople returns a page of the people whose home unit the caller holds
// people.manage at (AC-05, AC-73), by staff ID: ?limit= of them, 50 by
// default, after ?after=, the cursor the page before gave, and only those
// whose name or staff ID contains ?q=, trimmed, in any case. A search or
// cursor Postgres cannot hold as text is refused.
func listPeople(c *call) (int, any, error) {
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	limit, key, err := c.pageOf(2)
	if err != nil {
		return 0, nil, err
	}
	search := strings.TrimSpace(c.r.URL.Query().Get("q"))
	if !isText(search) {
		return 0, nil, errBadRequest
	}
	var after *people.Key
	if key != nil {
		if !isText(key[0]) || db.CheckID(key[1]) != nil {
			return 0, nil, errBadRequest
		}
		after = &people.Key{StaffID: key[0], ID: key[1]}
	}
	units, err := c.unitsAllowing(rbac.ManagePeople)
	if err != nil {
		return 0, nil, err
	}
	list, more, err := people.Page(c.ctx, c.tx, people.PageQuery{HomeUnits: units, Search: search,
		After: after, Limit: limit})
	if err != nil {
		return 0, nil, err
	}
	b := peopleBody{People: make([]personListBody, 0, len(list))}
	for _, p := range list {
		b.People = append(b.People, personListOf(p))
	}
	if more {
		last := list[len(list)-1]
		b.Next = pageCursor(last.StaffID, last.ID)
	}
	return http.StatusOK, b, nil
}

// isText reports whether s is text Postgres can hold: valid UTF-8 with no
// NUL byte.
func isText(s string) bool {
	return utf8.ValidString(s) && strings.IndexByte(s, 0) < 0
}

type membershipBody struct {
	UnitID string `json:"unitId"`
}

// addMembership gives a person a secondary unit (AC-05). It needs
// people.manage at the person's home unit and at the new unit.
func addMembership(c *call) (int, any, error) {
	in := c.body.(*membershipBody)
	p, err := c.managedPerson()
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(in.UnitID); err != nil {
		return 0, nil, err
	}
	if err := people.AddSecondary(c.ctx, c.tx, p.ID, in.UnitID); err != nil {
		return 0, nil, err
	}
	return c.membershipChanged("person.membership_added", p, nil, map[string]string{"unitId": strings.ToLower(in.UnitID)})
}

// removeMembership ends a secondary membership (AC-05). It needs
// people.manage at the person's home unit and at the unit; the home
// membership cannot be removed.
func removeMembership(c *call) (int, any, error) {
	p, err := c.managedPerson()
	if err != nil {
		return 0, nil, err
	}
	unitID := c.r.PathValue("unitId")
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	if err := people.RemoveSecondary(c.ctx, c.tx, p.ID, unitID); err != nil {
		return 0, nil, err
	}
	return c.membershipChanged("person.membership_removed", p, map[string]string{"unitId": strings.ToLower(unitID)}, nil)
}

// membershipChanged records a membership change of person p under their
// home unit and answers the person as they are now.
func (c *call) membershipChanged(action string, p people.Person, before, after map[string]string) (int, any, error) {
	if err := c.record(audit.Event{Action: action, TargetType: "person", TargetID: p.ID, TargetLabel: p.Name,
		ScopeUnitID: p.HomeUnitID, Before: before, After: after}); err != nil {
		return 0, nil, err
	}
	now, err := people.Get(c.ctx, c.tx, p.ID)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, personListOf(now), nil
}

type activeBody struct {
	Active *bool `json:"active"`
}

// setPersonActive deactivates or reactivates a person (AC-05). It needs
// people.manage at their home unit and, like an invite, every permission of
// each of their roles at its unit (AC-06): for a reactivation, of the roles
// they get back. Deactivating ends their sessions, and is refused for the
// organisation's last Org Admin. Setting the state a person already has
// changes nothing and is not audited; a deactivation request still ends
// their sessions. A deactivation settles the person's trades first
// (trade.Deactivated) and records what it did in person.deactivated:
// how many requests were withdrawn, listings cancelled and shifts flagged.
func setPersonActive(c *call) (int, any, error) {
	in := c.body.(*activeBody)
	if in.Active == nil {
		return 0, nil, errBadRequest
	}
	active := *in.Active
	p, err := c.managedPerson()
	if err != nil {
		return 0, nil, err
	}
	var settled *trade.Deactivation
	if !active {
		// An inactive person holds no permission, so the cover is checked
		// while they still hold theirs.
		if err := c.checkCoversPerson(p.ID); err != nil {
			return 0, nil, err
		}
		// This locks the person's row until tx ends, FOR NO KEY UPDATE.
		if err := rbac.CheckNotLastOrgAdmin(c.ctx, c.tx, p.ID); err != nil {
			return 0, nil, err
		}
		// Their requests are withdrawn, their listings cancelled and their
		// shifts flagged to the Roster Managers (AC-54), before the UPDATE
		// that marks them inactive, which locks their row as FOR UPDATE
		// does: a trade action holding a listing Deactivated waits for, and
		// telling them something, would otherwise deadlock with it. Their
		// state is read under the lock, so a deactivation that changes
		// nothing settles nothing.
		cur, err := people.Get(c.ctx, c.tx, p.ID)
		if err != nil {
			return 0, nil, err
		}
		if cur.Active {
			d, err := trade.Deactivated(c.ctx, c.tx, c.principal.PersonID, p.ID, c.now)
			if err != nil {
				return 0, nil, err
			}
			settled = &d
		}
	}
	changed, err := people.SetActive(c.ctx, c.tx, p.ID, active)
	if err != nil {
		return 0, nil, err
	}
	if !active {
		// Every deactivation request ends their sessions, even one that
		// changes nothing, so no session made around an earlier one
		// survives to a reactivation.
		if err := auth.EndSessions(c.ctx, c.tx, p.ID); err != nil {
			return 0, nil, err
		}
	}
	p.Active = active
	if !changed {
		return http.StatusOK, personListOf(p), nil
	}
	action := "person.deactivated"
	if active {
		action = "person.reactivated"
		// Only now, active in this transaction, do they hold their roles'
		// permissions; a refusal rolls the reactivation back.
		if err := c.checkCoversPerson(p.ID); err != nil {
			return 0, nil, err
		}
	}
	after := map[string]string{"active": strconv.FormatBool(active)}
	if settled != nil {
		after["withdrawn"] = strconv.Itoa(settled.Withdrawn)
		after["cancelled"] = strconv.Itoa(settled.Cancelled)
		after["flagged"] = strconv.Itoa(settled.Flagged)
	}
	if err := c.record(audit.Event{Action: action, TargetType: "person", TargetID: p.ID, TargetLabel: p.Name,
		ScopeUnitID: p.HomeUnitID, Before: map[string]string{"active": strconv.FormatBool(!active)},
		After: after}); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, personListOf(p), nil
}

// managedPerson takes the tree lock, as every people write does, then finds
// the person the path names and authorizes the call at their home unit.
func (c *call) managedPerson() (people.Person, error) {
	if err := c.lockTree(); err != nil {
		return people.Person{}, err
	}
	p, err := people.Get(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return people.Person{}, err
	}
	if err := c.authorize(p.HomeUnitID); err != nil {
		return people.Person{}, err
	}
	return p, nil
}

// checkCoversPerson refuses, with rbac.ErrEscalation, acting on a person
// who holds a permission the caller lacks where they hold it (AC-06).
func (c *call) checkCoversPerson(personID string) error {
	held, err := rbac.GrantsOf(c.ctx, c.tx, personID)
	if err != nil {
		return err
	}
	tree, err := c.loadTree()
	if err != nil {
		return err
	}
	return c.grants.CheckCovers(tree, held)
}

// checkCoversAssigned refuses, with rbac.ErrEscalation, acting on a person
// unless the caller covers every role their assignments give them, whether
// or not they are active (rbac.AssignedGrantsOf): an inactive person holds
// no permission, and the one who deactivated them may not be the caller.
func (c *call) checkCoversAssigned(personID string) error {
	held, err := rbac.AssignedGrantsOf(c.ctx, c.tx, personID)
	if err != nil {
		return err
	}
	tree, err := c.loadTree()
	if err != nil {
		return err
	}
	return c.grants.CheckCovers(tree, held)
}
