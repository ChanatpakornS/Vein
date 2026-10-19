package trade

import (
	"context"
	"fmt"
	"slices"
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
// An exceptID of "" leaves nothing out. A person or listing ID that is
// not a UUID returns an error wrapping db.ErrNotFound.
func Trades(ctx context.Context, tx pgx.Tx, personID string, from, to time.Time, exceptID string) (int, error) {
	n, err := TradesOf(ctx, tx, []string{personID}, from, to, exceptID)
	if err != nil {
		return 0, err
	}
	return n[strings.ToLower(personID)], nil
}

// TradesOf returns Trades for each of personIDs, by lower-cased person ID,
// in one statement (AC-74); a person with none is not in it. Each side of
// a trade is found through its own index (the decisions' holder and taker,
// the shifts' holder and time, the requests' requester), so the read grows
// with the people asked about, not with the organisation's trades.
func TradesOf(ctx context.Context, tx pgx.Tx, personIDs []string, from, to time.Time, exceptID string) (map[string]int, error) {
	for _, id := range personIDs {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("trades: person: %w", err)
		}
	}
	except, err := listingParam(exceptID)
	if err != nil {
		return nil, fmt.Errorf("trades: listing: %w", err)
	}
	out := map[string]int{}
	if len(personIDs) == 0 {
		return out, nil
	}
	// what is the decision or the listing a trade is, so that a trade a
	// person is on both sides of counts once.
	rows, err := tx.Query(ctx, `
		SELECT who::text, count(DISTINCT what)
		FROM (
		    SELECT d.holder_id AS who, d.id AS what
		    FROM trade_decisions d
		    JOIN listings l ON l.org_id = d.org_id AND l.id = d.listing_id AND l.kind = 'release'
		    JOIN shifts s ON s.org_id = d.org_id AND s.id = d.shift_id
		    WHERE d.outcome = 'approved' AND d.holder_id = ANY ($1::uuid[])
		      AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid
		    UNION ALL
		    SELECT d.taker_id, d.id
		    FROM trade_decisions d
		    JOIN listings l ON l.org_id = d.org_id AND l.id = d.listing_id AND l.kind = 'release'
		    JOIN shifts s ON s.org_id = d.org_id AND s.id = d.shift_id
		    WHERE d.outcome = 'approved' AND d.taker_id = ANY ($1::uuid[])
		      AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid
		    UNION ALL
		    SELECT s.holder_id, l.id
		    FROM shifts s
		    JOIN listings l ON l.org_id = s.org_id AND l.shift_id = s.id AND l.state = 'pending' AND l.kind = 'release'
		    WHERE s.holder_id = ANY ($1::uuid[]) AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid
		    UNION ALL
		    SELECT r.requester_id, l.id
		    FROM trade_requests r
		    JOIN listings l ON l.org_id = r.org_id AND l.id = r.listing_id AND l.picked_request_id = r.id
		         AND l.state = 'pending' AND l.kind = 'release'
		    JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		    WHERE r.requester_id = ANY ($1::uuid[]) AND s.starts_at >= $2 AND s.starts_at < $3
		      AND l.id IS DISTINCT FROM $4::uuid
		) t
		GROUP BY who`, personIDs, from, to, except)
	if err != nil {
		return nil, fmt.Errorf("trades: %w", err)
	}
	var who string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&who, &n}, func() error {
		out[strings.ToLower(who)] = n
		return nil
	}); err != nil {
		return nil, fmt.Errorf("trades: %w", err)
	}
	return out, nil
}

// PendingTakes returns the shifts person personID is taking in trades
// still pending, other than listing exceptID's: the shifts of the
// listings whose picked request is theirs (AC-42, AC-45). They count in
// the person's schedule before an approver decides. A shift of a roster
// that is not published (any more) is not listed: it is in no one's
// schedule. An exceptID of "" leaves nothing out. A person or listing ID
// that is not a UUID returns an error wrapping db.ErrNotFound.
func PendingTakes(ctx context.Context, tx pgx.Tx, personID, exceptID string) ([]string, error) {
	takes, err := PendingTakesOf(ctx, tx, []string{personID}, exceptID)
	if err != nil {
		return nil, err
	}
	return takes[strings.ToLower(personID)], nil
}

// PendingTakesOf returns PendingTakes for each of personIDs, by lower-cased
// person ID, each by shift ID, in one statement (AC-74); a person taking
// none is not in it.
func PendingTakesOf(ctx context.Context, tx pgx.Tx, personIDs []string, exceptID string) (map[string][]string, error) {
	for _, id := range personIDs {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("pending takes: person: %w", err)
		}
	}
	except, err := listingParam(exceptID)
	if err != nil {
		return nil, fmt.Errorf("pending takes: listing: %w", err)
	}
	out := map[string][]string{}
	if len(personIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT r.requester_id::text, l.shift_id::text
		FROM trade_requests r
		JOIN listings l ON l.org_id = r.org_id AND l.id = r.listing_id AND l.picked_request_id = r.id AND l.state = 'pending'
		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		JOIN rosters ro ON ro.org_id = s.org_id AND ro.id = s.roster_id AND ro.status = 'published'
		WHERE r.requester_id = ANY ($1::uuid[]) AND l.id IS DISTINCT FROM $2::uuid
		ORDER BY l.shift_id`, personIDs, except)
	if err != nil {
		return nil, fmt.Errorf("pending takes: %w", err)
	}
	var who, shift string
	if _, err := pgx.ForEachRow(rows, []any{&who, &shift}, func() error {
		k := strings.ToLower(who)
		out[k] = append(out[k], shift)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("pending takes: %w", err)
	}
	return out, nil
}

// listingParam returns listing ID id as the query's parameter: nil for
// "", which leaves nothing out, and an error wrapping db.ErrNotFound for
// an ID that is not a UUID, before Postgres refuses it and aborts the
// transaction.
func listingParam(id string) (*string, error) {
	if id == "" {
		return nil, nil
	}
	if err := db.CheckID(id); err != nil {
		return nil, err
	}
	return &id, nil
}

// checker runs the rules for trades in one request's work, counting each
// party's trades and pending takes once (AC-59). Like rules.Checker, it
// sees what the transaction saw when it first read each: its reads are
// valid only until the transaction first writes a shift, listing, request
// or decision. Call reset after each such write before checking again.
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

// reset forgets every count, pending take and rules.Checker read, so that
// the next check reads what the transaction has written since.
func (c *checker) reset() {
	clear(c.counts)
	clear(c.takes)
	c.rules.Reset()
}

// trades returns Trades for personID in month m, read once.
func (c *checker) trades(ctx context.Context, personID string, m roster.Month, exceptID string) (int, error) {
	k := countKey{personID: strings.ToLower(personID), exceptID: strings.ToLower(exceptID), month: m}
	if n, ok := c.counts[k]; ok {
		return n, nil
	}
	if err := c.preloadTrades(ctx, []string{personID}, m, exceptID); err != nil {
		return 0, err
	}
	return c.counts[k], nil
}

// preloadTrades reads, in one statement, Trades in month m for those of
// personIDs whose count the checker has not read (AC-74).
func (c *checker) preloadTrades(ctx context.Context, personIDs []string, m roster.Month, exceptID string) error {
	var want []string
	for _, id := range personIDs {
		k := countKey{personID: strings.ToLower(id), exceptID: strings.ToLower(exceptID), month: m}
		if _, ok := c.counts[k]; !ok && !slices.Contains(want, k.personID) {
			want = append(want, k.personID)
		}
	}
	if len(want) == 0 {
		return nil
	}
	loc := c.rules.Zone()
	from := time.Date(m.Year, m.Month, 1, 0, 0, 0, 0, loc)
	n, err := TradesOf(ctx, c.tx, want, from, from.AddDate(0, 1, 0), exceptID)
	if err != nil {
		return err
	}
	for _, id := range want {
		c.counts[countKey{personID: id, exceptID: strings.ToLower(exceptID), month: m}] = n[id]
	}
	return nil
}

// takesOf returns PendingTakes for personID other than listing exceptID's,
// read once.
func (c *checker) takesOf(ctx context.Context, personID, exceptID string) ([]string, error) {
	key := strings.ToLower(personID) + " " + strings.ToLower(exceptID)
	if takes, ok := c.takes[key]; ok {
		return takes, nil
	}
	if _, err := c.preloadTakes(ctx, []string{personID}, exceptID); err != nil {
		return nil, err
	}
	return c.takes[key], nil
}

// preloadTakes reads, in one statement, PendingTakes other than listing
// exceptID's for those of personIDs whose takes the checker has not read,
// and returns every shift they take that it read (AC-74).
func (c *checker) preloadTakes(ctx context.Context, personIDs []string, exceptID string) ([]string, error) {
	var want []string
	for _, id := range personIDs {
		key := strings.ToLower(id) + " " + strings.ToLower(exceptID)
		if _, ok := c.takes[key]; !ok && !slices.Contains(want, strings.ToLower(id)) {
			want = append(want, strings.ToLower(id))
		}
	}
	if len(want) == 0 {
		return nil, nil
	}
	got, err := PendingTakesOf(ctx, c.tx, want, exceptID)
	if err != nil {
		return nil, err
	}
	var all []string
	for _, id := range want {
		c.takes[id+" "+strings.ToLower(exceptID)] = got[id]
		all = append(all, got[id]...)
	}
	return all, nil
}

// prepare reads at once what checking takerIDs as takers of shift s, of
// listing listingID ("" for none), needs (AC-74): the takers and the
// holder, their tracks' rules and trades in s's month, the takers'
// pending takes and those shifts, s itself, and the takers' schedules
// around s. The checks that follow read nothing more, so a listing's
// requesters cost a fixed number of statements, however many they are.
func (c *checker) prepare(ctx context.Context, s roster.Shift, takerIDs []string, listingID string) error {
	if len(takerIDs) == 0 {
		return nil
	}
	parties := takerIDs
	if s.HolderID != "" {
		parties = append([]string{s.HolderID}, takerIDs...)
	}
	if err := c.rules.PreloadPeople(ctx, parties); err != nil {
		return err
	}
	if err := c.preloadTrades(ctx, parties, roster.MonthAt(s.StartsAt, c.rules.Zone()), listingID); err != nil {
		return err
	}
	takes, err := c.preloadTakes(ctx, takerIDs, listingID)
	if err != nil {
		return err
	}
	if err := c.rules.PreloadShifts(ctx, append([]string{s.ID}, takes...)); err != nil {
		return err
	}
	return c.rules.PreloadSchedules(ctx, takerIDs, s.StartsAt, s.EndsAt)
}

// prepareOpen reads at once what checking takerID as the taker of each of
// shifts needs (AC-59): the shifts and the shifts the taker takes in
// pending trades, the taker and the holders, their tracks' rules, their
// trades in each month the shifts start in, and the taker's schedule from
// the first start to the last end (openWindow). The checks of an open
// listing that follow, as no listing's (""), read nothing more.
func (c *checker) prepareOpen(ctx context.Context, takerID string, shifts []roster.Listed) error {
	ids := make([]string, 0, len(shifts))
	parties := []string{takerID}
	var months []roster.Month
	for _, s := range shifts {
		ids = append(ids, s.ID)
		if s.HolderID != "" && !slices.Contains(parties, s.HolderID) {
			parties = append(parties, s.HolderID)
		}
		if m := roster.MonthAt(s.StartsAt, c.rules.Zone()); !slices.Contains(months, m) {
			months = append(months, m)
		}
	}
	takes, err := c.preloadTakes(ctx, []string{takerID}, "")
	if err != nil {
		return err
	}
	if err := c.rules.PreloadShifts(ctx, slices.Concat(ids, takes)); err != nil {
		return err
	}
	if err := c.rules.PreloadPeople(ctx, parties); err != nil {
		return err
	}
	for _, m := range months {
		if err := c.preloadTrades(ctx, parties, m, ""); err != nil {
			return err
		}
	}
	first, last := openWindow(shifts)
	return c.rules.Preload(ctx, takerID, first, last)
}

// openWindow returns the earliest start and the latest end of shifts,
// whatever their order; zero times for none.
func openWindow(shifts []roster.Listed) (first, last time.Time) {
	for i, s := range shifts {
		if i == 0 || s.StartsAt.Before(first) {
			first = s.StartsAt
		}
		if i == 0 || s.EndsAt.After(last) {
			last = s.EndsAt
		}
	}
	return first, last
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
	if req.Adds, err = c.takesOf(ctx, takerID, listingID); err != nil {
		return rules.Report{}, err
	}
	return c.rules.Check(ctx, req)
}
