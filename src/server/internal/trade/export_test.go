package trade

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// CheckFor runs the rules for takerID taking shift s of listing listingID
// as every action does, for the tests.
func CheckFor(ctx context.Context, tx pgx.Tx, s roster.Shift, takerID, listingID string, now time.Time) (rules.Report, error) {
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return rules.Report{}, err
	}
	return c.check(ctx, s, takerID, listingID)
}
