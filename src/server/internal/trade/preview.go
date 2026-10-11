package trade

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Preview returns the rules' results for person personID taking listing
// listingID's shift at now, before they request it (AC-25, AC-28): what
// MakeRequest would check, written nowhere and locking nothing. The holder
// of the shift has no preview (ErrOwnShift). A listing of another
// organisation, or of a shift whose roster is not published, reads as
// missing (db.ErrNotFound).
func Preview(ctx context.Context, tx pgx.Tx, personID, listingID string, now time.Time) (rules.Report, error) {
	l, err := Get(ctx, tx, listingID)
	if err != nil {
		return rules.Report{}, err
	}
	s, err := publishedShift(ctx, tx, l.ShiftID)
	if err != nil {
		return rules.Report{}, err
	}
	if isHolder(s, personID) {
		return rules.Report{}, ErrOwnShift
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return rules.Report{}, err
	}
	return c.check(ctx, s, personID, l.ID)
}
