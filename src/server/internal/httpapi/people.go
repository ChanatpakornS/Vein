package httpapi

import (
	"bytes"
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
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
