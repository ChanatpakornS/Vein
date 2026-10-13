package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterexport"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// exportRoster answers unit unitID's published roster for a month as an
// Excel file (AC-51): one line per shift, by date and start, with the
// person who holds it after every approved trade and reassignment, the
// person the roster gave it to, and a vacancy as such. ?lang=th or en
// picks the file's language; the organisation's default language
// otherwise. It needs roster.manage at the unit; a month without a roster
// is 404 not_found, and a Draft, 409 roster_not_published. The workbook is
// written once the transaction has ended, in the template's body.
func exportRoster(c *call) (int, any, error) {
	unitID := strings.ToLower(c.r.PathValue("id"))
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	m, err := roster.ParseMonth(c.r.PathValue("month"))
	if err != nil {
		return 0, nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	u, ok := tree.Unit(unitID)
	if !ok {
		return 0, nil, fmt.Errorf("export roster: unit %s: %w", unitID, org.ErrUnknownUnit)
	}
	r, err := roster.Find(c.ctx, c.tx, unitID, m)
	if err != nil {
		return 0, nil, err
	}
	if r.Status != roster.StatusPublished {
		return 0, nil, rosterexport.ErrNotPublished
	}
	shifts, err := roster.Shifts(c.ctx, c.tx, r.ID)
	if err != nil {
		return 0, nil, err
	}
	types, err := shifttype.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	// Only the people the shifts name, not the organisation: a shift traded
	// across units is held by someone at home elsewhere, and a past member
	// stays named, but no one else's staff ID or name is read.
	named, err := people.ByIDs(c.ctx, c.tx, namedPeople(shifts))
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	lang := c.r.URL.Query().Get("lang")
	if !slices.Contains(org.Languages, lang) {
		s, err := org.GetSettings(c.ctx, c.tx)
		if err != nil {
			return 0, nil, err
		}
		if lang, err = exportLanguage(lang, s.DefaultLanguage); err != nil {
			return 0, nil, err
		}
	}
	rows, err := exportRows(shifts, types, named, loc)
	if err != nil {
		return 0, nil, err
	}
	name := templateFileName(u.Name, m)
	c.after = func() (int, any, error) {
		file, err := rosterexport.Workbook(lang, u.Name, m, rows)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, templateBody{FileName: name, File: file}, nil
	}
	return http.StatusOK, nil, nil
}

// namedPeople returns the distinct holders and rostered holders of shifts,
// in lower case, a vacancy's empty ID left out.
func namedPeople(shifts []roster.Shift) []string {
	seen := make(map[string]bool, len(shifts))
	var ids []string
	for _, s := range shifts {
		for _, id := range []string{s.HolderID, s.RosteredHolderID} {
			if id = strings.ToLower(id); id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// exportLanguage returns asked when it is one of org.Languages, and def,
// the organisation's default, otherwise. A default that is not one of them
// is an error rather than a silent Thai file.
func exportLanguage(asked, def string) (string, error) {
	if slices.Contains(org.Languages, asked) {
		return asked, nil
	}
	if !slices.Contains(org.Languages, def) {
		return "", fmt.Errorf("export roster: the organisation's default language %q is not one of %q", def, org.Languages)
	}
	return def, nil
}

// exportRows returns shifts as the export's lines, in their order, with
// times in loc: each shift's type from types, and its holder and rostered
// holder from named. A shift whose type, holder or rostered holder is not
// among those read is an error, never a vacancy or a blank, which would
// tell the manager a held shift is open.
func exportRows(shifts []roster.Shift, types []shifttype.Type, named []people.Person, loc *time.Location) ([]rosterexport.Row, error) {
	typeOf := make(map[string]shifttype.Type, len(types))
	for _, t := range types {
		typeOf[strings.ToLower(t.ID)] = t
	}
	personOf := make(map[string]people.Person, len(named))
	for _, p := range named {
		personOf[strings.ToLower(p.ID)] = p
	}
	find := func(s roster.Shift, role, id string) (people.Person, error) {
		if id == "" {
			return people.Person{}, nil
		}
		p, ok := personOf[strings.ToLower(id)]
		if !ok {
			return people.Person{}, fmt.Errorf("export roster: shift %s: %s %s is not among the people read", s.ID, role, id)
		}
		return p, nil
	}
	rows := make([]rosterexport.Row, 0, len(shifts))
	for _, s := range shifts {
		t, ok := typeOf[strings.ToLower(s.TypeID)]
		if !ok {
			// A type in use cannot be deleted, so this is a bug.
			return nil, fmt.Errorf("export roster: shift %s: type %s is not among the types read", s.ID, s.TypeID)
		}
		holder, err := find(s, "holder", s.HolderID)
		if err != nil {
			return nil, err
		}
		rostered, err := find(s, "rostered holder", s.RosteredHolderID)
		if err != nil {
			return nil, err
		}
		rows = append(rows, rosterexport.Row{Date: s.Date, Code: t.Code, Label: t.Label,
			Starts: s.StartsAt.In(loc).Format("15:04"), Ends: s.EndsAt.In(loc).Format("15:04"),
			HolderStaffID: holder.StaffID, Holder: holder.Name, Rostered: rostered.Name, Traded: s.Traded})
	}
	return rows, nil
}
