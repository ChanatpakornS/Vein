package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// unitBody is a unit as the API shows it; the root has no parentId.
type unitBody struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId,omitempty"`
	Name     string `json:"name"`
	Boundary bool   `json:"boundary"`
}

func unitOf(u org.Unit) unitBody {
	return unitBody{ID: u.ID, ParentID: u.ParentID, Name: u.Name, Boundary: u.Boundary}
}

// listUnits returns the whole unit tree, depth first from the root, to any
// member: every screen that names a unit needs it (AC-01).
func listUnits(c *call) (int, any, error) {
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	out := []unitBody{}
	for _, u := range tree.Units() {
		out = append(out, unitOf(u))
	}
	return http.StatusOK, out, nil
}

type newUnitBody struct {
	ParentID string `json:"parentId"`
	Name     string `json:"name"`
}

// createUnit adds a unit under a parent, at any depth (AC-01). It needs
// org.manage at the parent.
func createUnit(c *call) (int, any, error) {
	in := c.body.(*newUnitBody)
	if in.ParentID == "" {
		return 0, nil, errBadRequest
	}
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	if err := c.authorize(in.ParentID); err != nil {
		return 0, nil, err
	}
	u, err := org.AddUnit(c.ctx, c.tx, in.ParentID, in.Name)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "unit.created", TargetType: "unit", TargetID: u.ID, TargetLabel: u.Name,
		ScopeUnitID: u.ID, After: unitValues(u)}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, unitOf(u), nil
}

// unitChangeBody is a change to a unit: each field set is changed. A field
// sent as null is refused, as is an empty parentId: neither names a change.
type unitChangeBody struct {
	Name     *string `json:"name"`
	ParentID *string `json:"parentId"`
	Boundary *bool   `json:"boundary"`
}

// UnmarshalJSON decodes a change as the server decodes any body, with no
// unknown field, and refuses a field sent as null, which a pointer field
// would otherwise read as absent.
func (b *unitChangeBody) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, v := range fields {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return errBadRequest
		}
	}
	type plain unitChangeBody // without this method
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode((*plain)(b))
}

// updateUnit renames a unit, moves it with its subtree, or marks or unmarks
// it as a trading boundary (AC-01, AC-02). It needs org.manage at the unit
// and, for a move, at the old parent and the new one too. The changes apply
// together, in one write, or not at all; a change that changes nothing is
// not audited.
func updateUnit(c *call) (int, any, error) {
	in := c.body.(*unitChangeBody)
	if in.Name == nil && in.ParentID == nil && in.Boundary == nil {
		return 0, nil, errBadRequest
	}
	if in.ParentID != nil && *in.ParentID == "" {
		return 0, nil, errBadRequest
	}
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	before, err := org.GetUnit(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(before.ID); err != nil {
		return 0, nil, err
	}
	if in.ParentID != nil {
		// The root has no parent; UpdateUnit refuses to move it.
		if before.ParentID != "" {
			if err := c.authorize(before.ParentID); err != nil {
				return 0, nil, err
			}
		}
		if err := c.authorize(*in.ParentID); err != nil {
			return 0, nil, err
		}
	}
	after, err := org.UpdateUnit(c.ctx, c.tx, before.ID, org.UnitChange{Name: in.Name, ParentID: in.ParentID, Boundary: in.Boundary})
	if err != nil {
		return 0, nil, err
	}
	if after == before {
		return http.StatusOK, unitOf(after), nil
	}
	if err := c.record(audit.Event{Action: "unit.updated", TargetType: "unit", TargetID: after.ID, TargetLabel: after.Name,
		ScopeUnitID: after.ID, Before: unitValues(before), After: unitValues(after)}); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, unitOf(after), nil
}

// lockTree takes the organisation's lock before a structure write reads the
// tree it authorises against, so that no concurrent edit changes the tree
// between the check and the write, and drops any tree read before.
func (c *call) lockTree() error {
	if err := org.LockOrg(c.ctx, c.tx); err != nil {
		return err
	}
	c.tree = nil
	return nil
}

// unitValues are a unit's fields as an audit event's flat values.
func unitValues(u org.Unit) map[string]string {
	return map[string]string{"name": u.Name, "parentId": u.ParentID, "boundary": strconv.FormatBool(u.Boundary)}
}

// trackBody is a track with its ranks from the lowest (level 1) up.
type trackBody struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Ranks []rankBody `json:"ranks"`
}

type rankBody struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Level int    `json:"level"`
}

func trackOf(t track.Track) trackBody {
	b := trackBody{ID: t.ID, Name: t.Name, Ranks: []rankBody{}}
	for _, r := range t.Ranks {
		b.Ranks = append(b.Ranks, rankBody{ID: r.ID, Name: r.Name, Level: r.Level})
	}
	return b
}

// listTracks returns the tracks with their ranks, by name, to any member
// (AC-03).
func listTracks(c *call) (int, any, error) {
	tracks, err := track.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	out := []trackBody{}
	for _, t := range tracks {
		out = append(out, trackOf(t))
	}
	return http.StatusOK, out, nil
}

type newTrackBody struct {
	Name string `json:"name"`
	// Ranks run from the lowest to the highest.
	Ranks []string `json:"ranks"`
}

// createTrack adds a track with its ordered ranks (AC-03). A track applies
// across the organisation, so it needs org.manage at the root.
func createTrack(c *call) (int, any, error) {
	in := c.body.(*newTrackBody)
	root, err := c.root()
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(root); err != nil {
		return 0, nil, err
	}
	t, err := track.Create(c.ctx, c.tx, in.Name, in.Ranks)
	if err != nil {
		return 0, nil, err
	}
	names := make([]string, len(t.Ranks))
	for i, r := range t.Ranks {
		names[i] = r.Name
	}
	// The error is ignored because a []string always marshals.
	ranks, _ := json.Marshal(names)
	if err := c.record(audit.Event{Action: "track.created", TargetType: "track", TargetID: t.ID, TargetLabel: t.Name,
		ScopeUnitID: root, After: map[string]string{"name": t.Name, "ranks": string(ranks)}}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, trackOf(t), nil
}
