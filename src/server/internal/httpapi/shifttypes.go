package httpapi

import (
	"net/http"
	"strconv"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// shiftTypeBody is a shift type as the API shows and takes it (AC-04). start
// is the local time HH:MM; unitId is absent for a type that applies across
// the organisation.
type shiftTypeBody struct {
	ID            string `json:"id,omitempty"`
	Code          string `json:"code"`
	Label         string `json:"label"`
	Start         string `json:"start"`
	LengthMinutes int    `json:"lengthMinutes"`
	Colour        string `json:"colour"`
	TrackID       string `json:"trackId"`
	UnitID        string `json:"unitId,omitempty"`
}

func shiftTypeOf(t shifttype.Type) shiftTypeBody {
	return shiftTypeBody{ID: t.ID, Code: t.Code, Label: t.Label, Start: shifttype.Clock(t.Start), LengthMinutes: t.Length,
		Colour: t.Colour, TrackID: t.TrackID, UnitID: t.UnitID}
}

// fields returns b as the store takes it.
func (b shiftTypeBody) fields() (shifttype.Fields, error) {
	start, err := shifttype.ParseClock(b.Start)
	if err != nil {
		return shifttype.Fields{}, err
	}
	return shifttype.Fields{Code: b.Code, Label: b.Label, Start: start, Length: b.LengthMinutes, Colour: b.Colour,
		TrackID: b.TrackID, UnitID: b.UnitID}, nil
}

// listShiftTypes returns every shift type to any member: the roster and the
// listing views show them.
func listShiftTypes(c *call) (int, any, error) {
	types, err := shifttype.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	out := []shiftTypeBody{}
	for _, t := range types {
		out = append(out, shiftTypeOf(t))
	}
	return http.StatusOK, out, nil
}

// createShiftType adds a shift type (AC-04). It needs org.manage at its unit,
// or at the root for one that applies across the organisation.
func createShiftType(c *call) (int, any, error) {
	in := c.body.(*shiftTypeBody)
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	if err := c.authorizeTypeUnit(in.UnitID); err != nil {
		return 0, nil, err
	}
	f, err := in.fields()
	if err != nil {
		return 0, nil, err
	}
	t, err := shifttype.Create(c.ctx, c.tx, f)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "shift_type.created", TargetType: "shift_type", TargetID: t.ID,
		TargetLabel: t.Code + " " + t.Label, ScopeUnitID: t.UnitID, After: shiftTypeValues(t)}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, shiftTypeOf(t), nil
}

// updateShiftType changes every field of a shift type; a body without unitId
// makes the type organisation-wide. It needs org.manage where the type
// applies now and where it will apply. A change that changes nothing records
// no event.
func updateShiftType(c *call) (int, any, error) {
	in := c.body.(*shiftTypeBody)
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	before, err := shifttype.Get(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorizeTypeUnit(before.UnitID); err != nil {
		return 0, nil, err
	}
	if err := c.authorizeTypeUnit(in.UnitID); err != nil {
		return 0, nil, err
	}
	f, err := in.fields()
	if err != nil {
		return 0, nil, err
	}
	after, err := shifttype.Update(c.ctx, c.tx, before.ID, f)
	if err != nil {
		return 0, nil, err
	}
	if after == before {
		return http.StatusOK, shiftTypeOf(after), nil
	}
	if err := c.record(audit.Event{Action: "shift_type.updated", TargetType: "shift_type", TargetID: after.ID,
		TargetLabel: after.Code + " " + after.Label, ScopeUnitID: after.UnitID,
		Before: shiftTypeValues(before), After: shiftTypeValues(after)}); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, shiftTypeOf(after), nil
}

// authorizeTypeUnit authorizes the call at unitID, or at the root when a
// type has no unit. The caller takes the organisation's lock first
// (lockTree), so that the tree it authorises against is the one the write
// commits with.
func (c *call) authorizeTypeUnit(unitID string) error {
	if unitID == "" {
		root, err := c.root()
		if err != nil {
			return err
		}
		unitID = root
	}
	return c.authorize(unitID)
}

// shiftTypeValues are a shift type's fields as an audit event's flat values.
func shiftTypeValues(t shifttype.Type) map[string]string {
	return map[string]string{"code": t.Code, "label": t.Label, "start": shifttype.Clock(t.Start),
		"lengthMinutes": strconv.Itoa(t.Length), "colour": t.Colour, "trackId": t.TrackID, "unitId": t.UnitID}
}
