package trade

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Trades returns how many trades person personID gave or took, approved or
// pending, of shifts that start from from up to to, other than listing
// exceptID's (AC-45): what the trade quota counts before a trade. A trade
// is an approved release, where the person was its holder or its taker,
// or a pending one, where they hold the shift or made the picked request.
// Vacancies and reassignments are not trades of anyone's (decision D7).
// An exceptID of "" leaves nothing out. A person ID that is not a UUID
// returns an error wrapping db.ErrNotFound.
func Trades(ctx context.Context, tx pgx.Tx, personID string, from, to time.Time, exceptID string) (int, error) {
	if err := db.CheckID(personID); err != nil {
		return 0, fmt.Errorf("trades: person: %w", err)
	}
	var except *string
	if exceptID != "" {
		except = &exceptID
	}
	var n int
	err := tx.QueryRow(ctx, `
		SELECT (SELECT count(*)
		        FROM trade_decisions d
		        JOIN listings l ON l.org_id = d.org_id AND l.id = d.listing_id AND l.kind = 'release'
		        JOIN shifts s ON s.org_id = d.org_id AND s.id = d.shift_id
		        WHERE d.outcome = 'approved' AND (d.holder_id = $1 OR d.taker_id = $1)
		          AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid)
		     + (SELECT count(*)
		        FROM listings l
		        JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		        JOIN trade_requests r ON r.org_id = l.org_id AND r.id = l.picked_request_id
		        WHERE l.state = 'pending' AND l.kind = 'release' AND (s.holder_id = $1 OR r.requester_id = $1)
		          AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid)`,
		personID, from, to, except).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("trades: %w", err)
	}
	return n, nil
}

// PendingTakes returns the shifts person personID is taking in trades
// still pending, other than listing exceptID's: the shifts of the
// listings whose picked request is theirs (AC-42, AC-45). They count in
// the person's schedule before an approver decides.
func PendingTakes(ctx context.Context, tx pgx.Tx, personID, exceptID string) ([]string, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, fmt.Errorf("pending takes: person: %w", err)
	}
	var except *string
	if exceptID != "" {
		except = &exceptID
	}
	rows, err := tx.Query(ctx, `
		SELECT l.shift_id::text
		FROM listings l
		JOIN trade_requests r ON r.org_id = l.org_id AND r.id = l.picked_request_id
		WHERE l.state = 'pending' AND r.requester_id = $1 AND l.id IS DISTINCT FROM $2::uuid
		ORDER BY l.shift_id`, personID, except)
	if err != nil {
		return nil, fmt.Errorf("pending takes: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("pending takes: %w", err)
	}
	return ids, nil
}

// checker runs the rules for trades in one request's work, counting each
// party's trades and pending takes once (AC-59).
type checker struct {
	tx     pgx.Tx
	rules  *rules.Checker
	now    time.Time
	counts map[countKey]int
	takes  map[string][]string
}

type countKey struct {
	personID, exceptID string
	month              roster.Month
}

func newChecker(ctx context.Context, tx pgx.Tx, now time.Time) (*checker, error) {
	c, err := rules.NewChecker(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &checker{tx: tx, rules: c, now: now, counts: map[countKey]int{}, takes: map[string][]string{}}, nil
}

// trades returns Trades for personID in month m, read once.
func (c *checker) trades(ctx context.Context, personID string, m roster.Month, exceptID string) (int, error) {
	k := countKey{personID: strings.ToLower(personID), exceptID: exceptID, month: m}
	if n, ok := c.counts[k]; ok {
		return n, nil
	}
	loc := c.rules.Zone()
	from := time.Date(m.Year, m.Month, 1, 0, 0, 0, 0, loc)
	n, err := Trades(ctx, c.tx, personID, from, from.AddDate(0, 1, 0), exceptID)
	if err != nil {
		return 0, err
	}
	c.counts[k] = n
	return n, nil
}

// check runs the rules for takerID taking shift s, of listing listingID
// ("" for none, as in a reassignment), with the trades and pending takes
// of both sides other than this listing's (AC-42, AC-45).
func (c *checker) check(ctx context.Context, s roster.Shift, takerID, listingID string) (rules.Report, error) {
	m := roster.MonthAt(s.StartsAt, c.rules.Zone())
	req := rules.Request{ShiftID: s.ID, TakerID: takerID, Now: c.now}
	var err error
	if req.TakerTrades, err = c.trades(ctx, takerID, m, listingID); err != nil {
		return rules.Report{}, err
	}
	if s.HolderID != "" {
		if req.HolderTrades, err = c.trades(ctx, s.HolderID, m, listingID); err != nil {
			return rules.Report{}, err
		}
	}
	key := strings.ToLower(takerID) + " " + listingID
	takes, ok := c.takes[key]
	if !ok {
		if takes, err = PendingTakes(ctx, c.tx, takerID, listingID); err != nil {
			return rules.Report{}, err
		}
		c.takes[key] = takes
	}
	req.Adds = takes
	return c.rules.Check(ctx, req)
}
