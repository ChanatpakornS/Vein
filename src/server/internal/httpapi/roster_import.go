package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// rosterImportBody is a roster file to preview, or to apply. File, Apply
// and Revision are required, and PlanFingerprint to apply: a body without
// one is a bad request.
type rosterImportBody struct {
	// File is the .xlsx file, in base64.
	File []byte `json:"file"`
	// Apply writes the file; false previews what it would do.
	Apply *bool `json:"apply"`
	// Revision is the roster's revision as the caller's preview saw it, 0
	// for a month with no roster; Apply needs it.
	Revision *int `json:"revision"`
	// PlanFingerprint is the fingerprint of the plan the caller's preview
	// answered; Apply needs it.
	PlanFingerprint *string `json:"planFingerprint"`

	// hasFile reports that the body had a file, empty or not; file is the
	// read workbook, and readErr why it could not be read, as prepare left
	// them.
	hasFile bool
	file    *rosterimport.File
	readErr error
}

// prepare reads the file before the transaction begins, as importBody's
// does; its outcome waits until the caller is authorised.
func (b *rosterImportBody) prepare() {
	b.hasFile = b.File != nil
	b.file, b.readErr = rosterimport.Read(bytes.NewReader(b.File))
	b.File = nil
}

// maxChanges is the most added or removed shifts, and conflicts, an
// import answers with; the counts say how many there were.
const maxChanges = 500

// importedShiftBody is a shift an import adds or removes, as its preview
// shows it.
type importedShiftBody struct {
	Date        string    `json:"date"`
	ShiftTypeID string    `json:"shiftTypeId"`
	HolderID    string    `json:"holderId,omitempty"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
}

// rosterImportResultBody is what an import does, or would do: the roster's
// status and revision afterwards, the shifts it adds and removes, those of
// people no longer members of the unit first, how many it keeps, the problems of the cells it leaves out (AC-13), and the
// conflicts, the traded shifts and vacancies the file would change, which
// stay as they are (AC-16). PlanFingerprint names the whole plan, every
// shift added and removed and every problem, so that an apply saves only
// the plan its preview showed. Times are in the organisation's time zone
// (AC-57).
type rosterImportResultBody struct {
	Applied         bool                   `json:"applied"`
	Status          roster.Status          `json:"status"`
	Revision        int                    `json:"revision"`
	AddedCount      int                    `json:"addedCount"`
	RemovedCount    int                    `json:"removedCount"`
	Kept            int                    `json:"kept"`
	Added           []importedShiftBody    `json:"added"`
	Removed         []importedShiftBody    `json:"removed"`
	ProblemCount    int                    `json:"problemCount"`
	Problems        []rosterimport.Problem `json:"problems"`
	ConflictCount   int                    `json:"conflictCount"`
	Conflicts       []shiftBody            `json:"conflicts"`
	PlanFingerprint string                 `json:"planFingerprint"`
}

// importRoster previews or applies a roster file for a unit and month
// (AC-13, AC-16): the file becomes the roster, a Draft if the month had
// none. The rows and cells with problems, and new shifts that overlap
// another shift of their holder, are left out and reported, and the
// roster's shifts they cover stay as they are; the rest is saved. A traded
// shift or a vacancy is never changed or removed, and is reported as a
// conflict. Applying needs the revision and the plan fingerprint the
// preview answered, and is refused, 409 roster_stale, when the roster has
// changed since or the plan, worked out again, is not the one previewed,
// as when a holder has been given a shift elsewhere since. It needs
// roster.manage at the unit; the file's outcome is reported only once the
// caller is authorised.
func importRoster(c *call) (int, any, error) {
	in := c.body.(*rosterImportBody)
	if !in.hasFile || in.Apply == nil || in.Revision == nil || *in.Apply && (in.PlanFingerprint == nil || *in.PlanFingerprint == "") {
		return 0, nil, errBadRequest
	}
	unitID := strings.ToLower(c.r.PathValue("id"))
	// Whoever holds roster.manage nowhere is refused before the lock, so
	// they cannot hold up the writes that wait on it.
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	// The lock, so the roster read below is the one the import replaces,
	// and no other write makes a shift overlap between the check and the
	// write (decision D1).
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	if in.readErr != nil {
		return 0, nil, in.readErr
	}
	m, err := roster.ParseMonth(c.r.PathValue("month"))
	if err != nil {
		return 0, nil, err
	}
	rows, err := in.file.For(m)
	if err != nil {
		return 0, nil, err
	}
	pl, err := c.place(unitID, m)
	if err != nil {
		return 0, nil, err
	}
	all, err := people.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	types, err := shifttype.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	wanted, problems, holds := rosterimport.ResolveWithHolds(rows, all, types, pl)
	r, err := roster.Find(c.ctx, c.tx, unitID, m)
	if err != nil && !errors.Is(err, roster.ErrNoRoster) {
		return 0, nil, err
	}
	var current []roster.Shift
	if r.ID != "" {
		if current, err = roster.Shifts(c.ctx, c.tx, r.ID); err != nil {
			return 0, nil, err
		}
	}
	shifts := make([]roster.NewShift, len(wanted))
	for i, w := range wanted {
		shifts[i] = w.Shift
	}
	others, err := c.heldElsewhere(r.ID, shifts)
	if err != nil {
		return 0, nil, err
	}
	im := roster.PlanImport(current, shifts, others, holds)
	for _, i := range im.Overlaps {
		problems = append(problems, wanted[i].Problem("shift_overlap"))
	}
	slices.SortStableFunc(problems, func(a, b rosterimport.Problem) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return a.Day - b.Day
	})
	b := rosterImportResultBody{Status: roster.StatusNone, Revision: r.Revision, AddedCount: len(im.Add),
		RemovedCount: len(im.Remove), Kept: im.Kept, Added: []importedShiftBody{}, Removed: []importedShiftBody{},
		ProblemCount: len(problems), Problems: append([]rosterimport.Problem{}, problems[:min(len(problems), maxProblems)]...),
		ConflictCount: len(im.Protected), Conflicts: []shiftBody{}, PlanFingerprint: planFingerprint(im, shifts, problems)}
	if r.ID != "" {
		b.Status = r.Status
	}
	for _, i := range im.Add[:min(len(im.Add), maxChanges)] {
		s := shifts[i]
		b.Added = append(b.Added, importedShiftBody{Date: s.Date, ShiftTypeID: s.TypeID, HolderID: s.HolderID,
			StartsAt: s.StartsAt.In(pl.Loc), EndsAt: s.EndsAt.In(pl.Loc)})
	}
	for _, s := range removalsListed(im.Remove, all, unitID) {
		b.Removed = append(b.Removed, importedShiftBody{Date: s.Date, ShiftTypeID: s.TypeID, HolderID: s.HolderID,
			StartsAt: s.StartsAt.In(pl.Loc), EndsAt: s.EndsAt.In(pl.Loc)})
	}
	for _, s := range im.Protected[:min(len(im.Protected), maxChanges)] {
		b.Conflicts = append(b.Conflicts, shiftOf(s, pl.Loc))
	}
	if !*in.Apply {
		return http.StatusOK, b, nil
	}
	if *in.Revision != r.Revision {
		return 0, nil, fmt.Errorf("import roster of unit %s for %s at revision %d, now %d: %w",
			unitID, m, *in.Revision, r.Revision, roster.ErrStaleRoster)
	}
	if *in.PlanFingerprint != b.PlanFingerprint {
		return 0, nil, fmt.Errorf("import roster of unit %s for %s: the plan is no longer the one previewed: %w",
			unitID, m, roster.ErrStaleRoster)
	}
	b.Applied = true
	if len(im.Add) == 0 && len(im.Remove) == 0 {
		// Nothing changes, so nothing is counted or recorded.
		return http.StatusOK, b, nil
	}
	if r, err = c.writeImport(unitID, m, im, shifts, all, types); err != nil {
		return 0, nil, err
	}
	b.Status, b.Revision = r.Status, r.Revision
	return http.StatusOK, b, nil
}

// removalsListed returns, in a new slice, the first maxChanges of remove
// as an import lists them: the shifts of people who are no longer members
// of unit unitID first, as a file has no row for them (open question 8),
// then the rest, each in remove's order. A holder all does not name is not
// taken for a former member.
func removalsListed(remove []roster.Shift, all []people.Person, unitID string) []roster.Shift {
	former := make(map[string]bool, len(all))
	for _, p := range all {
		if !isMember(p, unitID) {
			former[strings.ToLower(p.ID)] = true
		}
	}
	isFormer := func(s roster.Shift) bool { return s.HolderID != "" && former[strings.ToLower(s.HolderID)] }
	listed := make([]roster.Shift, 0, min(len(remove), maxChanges))
	for _, first := range []bool{true, false} {
		for _, s := range remove {
			if len(listed) == maxChanges {
				return listed
			}
			if isFormer(s) == first {
				listed = append(listed, s)
			}
		}
	}
	return listed
}

// heldElsewhere returns the shifts that the holders of shifts hold in
// rosters other than rosterID's and that share a moment with the span of
// shifts.
func (c *call) heldElsewhere(rosterID string, shifts []roster.NewShift) ([]roster.Shift, error) {
	if len(shifts) == 0 {
		return nil, nil
	}
	var holders []string
	seen := make(map[string]bool)
	from, to := shifts[0].StartsAt, shifts[0].EndsAt
	for _, s := range shifts {
		if k := strings.ToLower(s.HolderID); !seen[k] {
			seen[k] = true
			holders = append(holders, s.HolderID)
		}
		if s.StartsAt.Before(from) {
			from = s.StartsAt
		}
		if s.EndsAt.After(to) {
			to = s.EndsAt
		}
	}
	held, err := roster.HeldBetween(c.ctx, c.tx, holders, from, to)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(held, func(s roster.Shift) bool { return rosterID != "" && strings.EqualFold(s.RosterID, rosterID) }), nil
}

// planFingerprint returns a fingerprint of the plan im makes of shifts,
// the file's, with problems: every shift it adds and every one it removes,
// and every problem, in an order of their own, so that the same plan has
// the same fingerprint however it was worked out.
func planFingerprint(im roster.Import, shifts []roster.NewShift, problems []rosterimport.Problem) string {
	lines := make([]string, 0, len(im.Add)+len(im.Remove)+len(problems))
	for _, i := range im.Add {
		s := shifts[i]
		lines = append(lines, fmt.Sprintf("add\t%s\t%s\t%s\t%d\t%d", s.Date, strings.ToLower(s.TypeID),
			strings.ToLower(s.HolderID), s.StartsAt.Unix(), s.EndsAt.Unix()))
	}
	for _, s := range im.Remove {
		lines = append(lines, "remove\t"+strings.ToLower(s.ID))
	}
	for _, p := range problems {
		lines = append(lines, fmt.Sprintf("problem\t%d\t%s\t%d\t%s", p.Line, p.Column, p.Day, p.Code))
	}
	slices.Sort(lines)
	h := sha256.New()
	for _, l := range lines {
		h.Write([]byte(l + "\n")) // a hash.Hash's Write never fails
	}
	return hex.EncodeToString(h.Sum(nil))
}

// writeImport writes im into unit unitID's roster for month m, making it
// if there is none, and audits each shift it adds and removes and the
// import as a whole, in one batch. It returns the roster as it then is.
func (c *call) writeImport(unitID string, m roster.Month, im roster.Import, shifts []roster.NewShift,
	all []people.Person, types []shifttype.Type) (roster.Roster, error) {
	r, created, err := roster.Ensure(c.ctx, c.tx, unitID, m)
	if err != nil {
		return roster.Roster{}, err
	}
	removed := make([]string, len(im.Remove))
	for i, s := range im.Remove {
		removed[i] = s.ID
	}
	// Removing a shift cancels its active listing and tells everyone
	// involved first, as removeShift does (AC-17).
	if _, err := trade.ShiftsChanged(c.ctx, c.tx, c.principal.PersonID, removed, c.now); err != nil {
		return roster.Roster{}, err
	}
	if err := roster.Remove(c.ctx, c.tx, removed); err != nil {
		return roster.Roster{}, err
	}
	toAdd := make([]roster.NewShift, len(im.Add))
	for i, j := range im.Add {
		toAdd[i] = shifts[j]
	}
	added, err := roster.Add(c.ctx, c.tx, r, toAdd)
	if err != nil {
		return roster.Roster{}, err
	}
	if r, err = roster.Touch(c.ctx, c.tx, r.ID, r.Revision); err != nil {
		return roster.Roster{}, err
	}
	names := make(map[string]string, len(all))
	for _, p := range all {
		names[strings.ToLower(p.ID)] = p.Name
	}
	codes := make(map[string]string, len(types))
	for _, t := range types {
		codes[strings.ToLower(t.ID)] = t.Code
	}
	tree, err := c.loadTree()
	if err != nil {
		return roster.Roster{}, err
	}
	u, ok := tree.Unit(r.UnitID)
	if !ok {
		return roster.Roster{}, fmt.Errorf("roster %s: %w", r.ID, org.ErrUnknownUnit)
	}
	rosterEvent := func(action string, after map[string]string) audit.Event {
		return audit.Event{Action: action, TargetType: "roster", TargetID: r.ID,
			TargetLabel: strings.TrimSpace(u.Name + " " + r.Month.String()), ScopeUnitID: r.UnitID, After: after}
	}
	shiftEvent := func(action string, s roster.Shift, before, after map[string]string) audit.Event {
		label := strings.TrimSpace(names[strings.ToLower(s.HolderID)] + " " + s.Date + " " + codes[strings.ToLower(s.TypeID)])
		return audit.Event{Action: action, TargetType: "shift", TargetID: s.ID, TargetLabel: label,
			ScopeUnitID: s.UnitID, Before: before, After: after}
	}
	events := make([]audit.Event, 0, len(added)+len(im.Remove)+2)
	if created {
		events = append(events, rosterEvent("roster.created", map[string]string{"status": string(roster.StatusDraft)}))
	}
	for _, s := range im.Remove {
		events = append(events, shiftEvent("shift.deleted", s, shiftValues(s), nil))
	}
	for _, s := range added {
		events = append(events, shiftEvent("shift.created", s, nil, shiftValues(s)))
	}
	events = append(events, rosterEvent("roster.imported", map[string]string{"added": strconv.Itoa(len(added)),
		"removed": strconv.Itoa(len(im.Remove)), "kept": strconv.Itoa(im.Kept)}))
	if err := audit.RecordAll(c.ctx, c.tx, audit.Person(c.principal.PersonID), events); err != nil {
		return roster.Roster{}, err
	}
	return r, nil
}

// templateBody is a roster template: its file name and the .xlsx file, in
// base64.
type templateBody struct {
	FileName string `json:"fileName"`
	File     []byte `json:"file"`
}

// rosterTemplate answers the template of unit unitID's roster for a month
// (AC-13): a row for each active member of the unit, by staff ID, filled
// in with the codes of the roster's shifts under the person the roster gave
// each to, so that a traded shift is recognised when the file comes back
// (AC-16), and a second sheet of the codes that apply at the unit.
// Importing it unchanged changes nothing, but for the shifts of anyone who
// is no longer an active member, who is no row of it and whose shifts it
// so removes, a traded one aside (open question 8). It needs roster.manage
// at the unit, and reads without the organisation's lock. The workbook is
// written once the transaction has ended.
func rosterTemplate(c *call) (int, any, error) {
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
		return 0, nil, fmt.Errorf("roster template: unit %s: %w", unitID, org.ErrUnknownUnit)
	}
	var shifts []roster.Shift
	r, err := roster.Find(c.ctx, c.tx, unitID, m)
	switch {
	case errors.Is(err, roster.ErrNoRoster):
	case err != nil:
		return 0, nil, err
	default:
		if shifts, err = roster.Shifts(c.ctx, c.tx, r.ID); err != nil {
			return 0, nil, err
		}
	}
	// The types are read after the shifts, so every shift's type is among
	// them: a type in use cannot be deleted.
	types, err := shifttype.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	tracks, err := track.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	members, err := people.Members(c.ctx, c.tx, unitID)
	if err != nil {
		return 0, nil, err
	}
	rows, err := templateRows(m, members, shifts, types)
	if err != nil {
		return 0, nil, err
	}
	codes := unitCodes(tree, unitID, types, tracks)
	name := templateFileName(u.Name, m)
	c.after = func() (int, any, error) {
		file, err := rosterimport.Template(m, rows, codes)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, templateBody{FileName: name, File: file}, nil
	}
	return http.StatusOK, nil, nil
}

// templateRows returns a template row for each active person of members,
// in their order, with the codes of the shifts of month m that the roster
// gave them, those since traded included. A shift the roster gave no
// active member, or no one, is no row's.
func templateRows(m roster.Month, members []people.Person, shifts []roster.Shift, types []shifttype.Type) ([]rosterimport.TemplateRow, error) {
	codeOf := make(map[string]string, len(types))
	for _, t := range types {
		codeOf[strings.ToLower(t.ID)] = t.Code
	}
	rowOf := make(map[string]int, len(members))
	rows := make([]rosterimport.TemplateRow, 0, len(members))
	for _, p := range members {
		if p.Active {
			rowOf[strings.ToLower(p.ID)] = len(rows)
			rows = append(rows, rosterimport.TemplateRow{StaffID: p.StaffID, Name: p.Name})
		}
	}
	for _, s := range shifts {
		i, ok := rowOf[strings.ToLower(s.RosteredHolderID)]
		if !ok || s.RosteredHolderID == "" {
			continue
		}
		code, ok := codeOf[strings.ToLower(s.TypeID)]
		if !ok {
			// A type in use cannot be deleted, so this is a bug, not a
			// missing row.
			return nil, fmt.Errorf("roster template: shift %s: type %s is not among the types read", s.ID, s.TypeID)
		}
		d, err := m.Day(s.Date)
		if err != nil {
			return nil, fmt.Errorf("roster template: shift %s of roster %s: %v", s.ID, m, err) // not the caller's date
		}
		rows[i].Days[d-1] = append(rows[i].Days[d-1], code)
	}
	return rows, nil
}

// unitCodes returns the codes of types that apply at unit unitID, those of
// the whole organisation and those of unitID or a unit above it, in the
// order of types, each with its track's name.
func unitCodes(tree *org.Tree, unitID string, types []shifttype.Type, tracks []track.Track) []rosterimport.Code {
	trackName := make(map[string]string, len(tracks))
	for _, t := range tracks {
		trackName[strings.ToLower(t.ID)] = t.Name
	}
	var codes []rosterimport.Code
	for _, t := range types {
		if t.UnitID != "" {
			if inside, err := tree.Contains(t.UnitID, unitID); err != nil || !inside {
				continue
			}
		}
		codes = append(codes, rosterimport.Code{Code: t.Code, Label: t.Label, Track: trackName[strings.ToLower(t.TrackID)],
			Start: t.Start, Length: t.Length})
	}
	return codes
}

// templateFileName is the name a template of unit unitName's roster for
// month m is saved as, each character a file name cannot hold, a control
// character included, written as "-".
func templateFileName(unitName string, m roster.Month) string {
	clean := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || unicode.IsControl(r) {
			return '-'
		}
		return r
	}, unitName)
	return strings.TrimSpace(clean+" "+m.String()) + ".xlsx"
}
