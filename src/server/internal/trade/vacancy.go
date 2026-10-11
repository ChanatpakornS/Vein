package trade

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// Errors of vacancies.
var (
	// ErrNotPublished reports a vacancy for a unit and month whose roster
	// is not published: a vacancy is traded, and only a published roster's
	// shifts are (AC-14, decision D12).
	ErrNotPublished = errors.New("the unit's roster for the month is not published")
	// ErrTypeElsewhere reports a shift type of a unit that is neither the
	// vacancy's unit nor one of its ancestors (AC-04).
	ErrTypeElsewhere = errors.New("the shift type does not apply at this unit")
)

// Vacancy is an unassigned shift an approver posts (AC-32).
type Vacancy struct {
	UnitID string
	// Date is the local date the shift starts on, YYYY-MM-DD.
	Date   string
	TypeID string
	// MinRankID is the minimum rank; empty is the lowest rank of the
	// type's track.
	MinRankID string
}

// PostVacancy adds vacancy v to its unit's published roster for poster
// posterID at now and lists it: a vacancy listing in OPEN (AC-32), which
// eligible people request and whose approval is the pick. The shift's
// track is its type's (AC-15), and it starts at the type's start on v.Date
// in the organisation's time zone. It refuses a roster that is missing or
// not published (ErrNotPublished), a type of another branch
// (ErrTypeElsewhere), a minimum rank of another track
// (roster.ErrRankNotInTrack), a bad date (roster.ErrInvalidDate), and a
// shift whose cutoff has passed (ErrCutoffPassed), before it writes
// anything. The caller checks that the poster holds vacancy.post at
// v.UnitID. It holds the organisation's lock and counts a change to the
// roster (roster.Touch), as every roster write does, and records
// vacancy.posted.
func PostVacancy(ctx context.Context, tx pgx.Tx, posterID string, v Vacancy, now time.Time) (Listing, roster.Shift, error) {
	if err := db.CheckID(posterID); err != nil {
		return Listing{}, roster.Shift{}, fmt.Errorf("poster: %w", err)
	}
	d, err := time.Parse(time.DateOnly, v.Date)
	if err != nil {
		return Listing{}, roster.Shift{}, roster.ErrInvalidDate
	}
	if err := org.LockOrg(ctx, tx); err != nil {
		return Listing{}, roster.Shift{}, err
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if _, ok := tree.Unit(strings.ToLower(v.UnitID)); !ok {
		return Listing{}, roster.Shift{}, fmt.Errorf("unit %q: %w", v.UnitID, db.ErrNotFound)
	}
	st, err := shifttype.Get(ctx, tx, v.TypeID)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if st.UnitID != "" {
		inside, err := tree.Contains(st.UnitID, strings.ToLower(v.UnitID))
		if err != nil {
			return Listing{}, roster.Shift{}, err
		}
		if !inside {
			return Listing{}, roster.Shift{}, ErrTypeElsewhere
		}
	}
	rank := v.MinRankID
	if rank == "" {
		if rank, err = lowestRank(ctx, tx, st.TrackID); err != nil {
			return Listing{}, roster.Shift{}, err
		}
	}
	r, err := roster.Find(ctx, tx, v.UnitID, roster.Month{Year: d.Year(), Month: d.Month()})
	if errors.Is(err, roster.ErrNoRoster) {
		return Listing{}, roster.Shift{}, ErrNotPublished
	} else if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if r.Status != roster.StatusPublished {
		return Listing{}, roster.Shift{}, ErrNotPublished
	}
	o, err := org.Get(ctx, tx)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	start, end, err := roster.Times(loc, v.Date, st)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if err := beforeCutoff(ctx, tx, roster.Shift{StartsAt: start}, now); err != nil {
		return Listing{}, roster.Shift{}, err
	}
	s, err := roster.AddVacancy(ctx, tx, r, roster.NewShift{Date: v.Date, TypeID: st.ID, TrackID: st.TrackID, MinRankID: rank,
		StartsAt: start, EndsAt: end})
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	// A vacancy changes the roster, so a Roster Manager saving the roster
	// as read before is told it is stale (ErrStaleRoster), as after every
	// roster write.
	if _, err := roster.Touch(ctx, tx, r.ID, r.Revision); err != nil {
		return Listing{}, roster.Shift{}, err
	}
	l, err := insertListing(ctx, tx, s.ID, KindVacancy, posterID, 0, "")
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	err = record(ctx, tx, audit.Person(posterID), "vacancy.posted", s, nil,
		map[string]string{"listingId": l.ID, "typeId": st.ID, "minRankId": rank, "state": string(Open)})
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	return l, s, nil
}

// lowestRank returns the lowest rank of track trackID (AC-32), or an error
// wrapping db.ErrNotFound for a track with none.
func lowestRank(ctx context.Context, tx pgx.Tx, trackID string) (string, error) {
	tracks, err := track.List(ctx, tx)
	if err != nil {
		return "", err
	}
	for _, t := range tracks {
		if strings.EqualFold(t.ID, trackID) && len(t.Ranks) > 0 {
			return t.Ranks[0].ID, nil
		}
	}
	return "", fmt.Errorf("track %q: %w", trackID, db.ErrNotFound)
}
