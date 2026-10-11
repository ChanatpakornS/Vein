package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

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
	// Everyone, not only the unit's members: a shift traded across units is
	// held by someone at home elsewhere, and a past member stays named.
	everyone, err := people.List(c.ctx, c.tx)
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
		lang = s.DefaultLanguage
	}
	typeOf := make(map[string]shifttype.Type, len(types))
	for _, t := range types {
		typeOf[strings.ToLower(t.ID)] = t
	}
	personOf := make(map[string]people.Person, len(everyone))
	for _, p := range everyone {
		personOf[strings.ToLower(p.ID)] = p
	}
	rows := make([]rosterexport.Row, 0, len(shifts))
	for _, s := range shifts {
		t, ok := typeOf[strings.ToLower(s.TypeID)]
		if !ok {
			// A type in use cannot be deleted, so this is a bug.
			return 0, nil, fmt.Errorf("export roster: shift %s: type %s is not among the types read", s.ID, s.TypeID)
		}
		row := rosterexport.Row{Date: s.Date, Code: t.Code, Label: t.Label,
			Starts: s.StartsAt.In(loc).Format("15:04"), Ends: s.EndsAt.In(loc).Format("15:04"), Traded: s.Traded}
		if p, ok := personOf[strings.ToLower(s.HolderID)]; ok {
			row.HolderStaffID, row.Holder = p.StaffID, p.Name
		}
		if p, ok := personOf[strings.ToLower(s.RosteredHolderID)]; ok {
			row.Rostered = p.Name
		}
		rows = append(rows, row)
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
