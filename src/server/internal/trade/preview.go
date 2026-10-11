package trade

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Preview returns the rules' results for person personID taking listing
// listingID's shift at now, before they request it (AC-25, AC-28): what
// MakeRequest would check, written nowhere and locking nothing. It first
// refuses as MakeRequest does whom MakeRequest would refuse before the
// rules run (requestable; RequestRefused reports these): a listing no
// longer open, the holder (ErrOwnShift), a person not active, a shift past
// its cutoff, a person rejected before and one with a live request. A
// listing of another organisation, or of a shift whose roster is not
// published, reads as missing (db.ErrNotFound).
func Preview(ctx context.Context, tx pgx.Tx, personID, listingID string, now time.Time) (rules.Report, error) {
	l, err := Get(ctx, tx, listingID)
	if err != nil {
		return rules.Report{}, err
	}
	s, err := requestable(ctx, tx, personID, l, now)
	if err != nil {
		return rules.Report{}, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return rules.Report{}, err
	}
	return c.check(ctx, s, personID, l.ID)
}
