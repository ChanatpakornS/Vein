package httpapi

import (
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// noticeBody is an in-app notice as the app shows it. roster is set for a
// notice about a roster, and shiftId for one about a trade of a shift.
type noticeBody struct {
	ID        string            `json:"id"`
	Kind      notice.Kind       `json:"kind"`
	CreatedAt time.Time         `json:"createdAt"`
	Read      bool              `json:"read"`
	Roster    *noticeRosterBody `json:"roster,omitempty"`
	// ShiftID is the shift a trade notice is about; absent once the shift
	// is removed (AC-17).
	ShiftID string `json:"shiftId,omitempty"`
	// RosterChange is, for a listing cancelled because a Roster Manager
	// changed or removed its shift, the shift as it was (AC-64); absent
	// for every other notice.
	RosterChange *noticeShiftBody `json:"rosterChange,omitempty"`
	// Count is how many listings a digest names (AC-49); absent for other
	// kinds.
	Count int `json:"count,omitempty"`
}

// noticeRosterBody is the roster a notice is about: its unit, by name, and
// its month.
type noticeRosterBody struct {
	ID       string `json:"id"`
	UnitID   string `json:"unitId"`
	UnitName string `json:"unitName"`
	Month    string `json:"month"`
}

// noticeShiftBody is a shift as a notice kept it: its local date,
// YYYY-MM-DD, its shift type's code and label, and its unit's name.
type noticeShiftBody struct {
	Date     string `json:"date"`
	Code     string `json:"code"`
	Label    string `json:"label"`
	UnitName string `json:"unitName"`
}

// noticesBody is notice.MaxListed of the caller's notices, unread first,
// then newest first, and how many of theirs are unread.
type noticesBody struct {
	Unread  int          `json:"unread"`
	Notices []noticeBody `json:"notices"`
}

// listNotices answers the caller's own notices, unread first (AC-10,
// AC-14), their times in the organisation's time zone (AC-57).
func listNotices(c *call) (int, any, error) {
	list, unread, err := notice.List(c.ctx, c.tx, c.principal.PersonID)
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
	b := noticesBody{Unread: unread, Notices: make([]noticeBody, 0, len(list))}
	for _, n := range list {
		nb := noticeBody{ID: n.ID, Kind: n.Kind, CreatedAt: n.CreatedAt.In(loc), Read: !n.ReadAt.IsZero(),
			ShiftID: n.ShiftID, Count: n.Count}
		if n.RosterID != "" {
			// A roster's unit is always in the tree: units are never
			// deleted while a roster names them (rosters_unit_fk).
			u, _ := tree.Unit(n.UnitID)
			nb.Roster = &noticeRosterBody{ID: n.RosterID, UnitID: n.UnitID, UnitName: u.Name, Month: n.Month}
		}
		if c := n.RosterChange; c != nil {
			nb.RosterChange = &noticeShiftBody{Date: c.Date, Code: c.Code, Label: c.Label, UnitName: c.Unit}
		}
		b.Notices = append(b.Notices, nb)
	}
	return http.StatusOK, b, nil
}

// readNoticesBody names the notices the caller has read. ids is required:
// a body without it, or with null, is a bad request; an empty list is not.
type readNoticesBody struct {
	IDs []string `json:"ids"`
}

// readNotices marks those of the named notices that are the caller's own
// as read (AC-14). IDs of notices that are not theirs are passed over, so
// that one notice read twice, or in two tabs, is not an error; more than
// notice.MaxListed at once, or an ID that is not a UUID, is.
func readNotices(c *call) (int, any, error) {
	in := c.body.(*readNoticesBody)
	// encoding/json leaves the slice nil only when ids is absent or null.
	if in.IDs == nil || len(in.IDs) > notice.MaxListed {
		return 0, nil, errBadRequest
	}
	for _, id := range in.IDs {
		if db.CheckID(id) != nil {
			return 0, nil, errBadRequest
		}
	}
	if _, err := notice.MarkRead(c.ctx, c.tx, c.principal.PersonID, in.IDs); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}
