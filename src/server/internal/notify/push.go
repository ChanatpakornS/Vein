package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// The outbox's bounds.
const (
	// MaxTries is how many times a notice is claimed before it fails.
	MaxTries = 5
	// MaxAge is how old a notice may be and still be pushed: an older one,
	// such as one that waited while pushing was off, fails instead, since
	// it would arrive too late to help.
	MaxAge = 24 * time.Hour
	// claimFor is how long a push owns the notices it claimed; after that,
	// as after a crash, the next push claims them again. The notice's ID
	// is LINE's retry key, so LINE takes a message once.
	claimFor = 5 * time.Minute
	// batch is the most notices one organisation pushes in one round.
	batch = 100
)

// retryAfter is how long a notice waits after its tries'th failed try.
func retryAfter(tries int) time.Duration {
	switch tries {
	case 1:
		return time.Minute
	case 2:
		return 5 * time.Minute
	case 3:
		return 15 * time.Minute
	}
	return time.Hour
}

// Pushed counts what a push did with its notices, and what a round did:
// the reminders it gave, and then its pushes.
type Pushed struct {
	// Reminded is how many listings' reminders a round gave (AC-47); a
	// push alone gives none.
	Reminded int
	// Digests is how many daily digests a round gave (AC-49); a push
	// alone gives none.
	Digests int
	// Sent went to LINE.
	Sent int
	// Unlinked are in the app only: the person has no LINE linked (AC-10).
	Unlinked int
	// NoChannel are in the app only: the organisation has not connected
	// its LINE Official Account (AC-08).
	NoChannel int
	// Failed will not be tried again: LINE refused them, every try failed,
	// or they were older than MaxAge.
	Failed int
	// Retrying will be tried again.
	Retrying int
}

func (p *Pushed) add(o Pushed) {
	p.Reminded += o.Reminded
	p.Digests += o.Digests
	p.Sent += o.Sent
	p.Unlinked += o.Unlinked
	p.NoChannel += o.NoChannel
	p.Failed += o.Failed
	p.Retrying += o.Retrying
}

// job is one claimed notice and its message.
type job struct {
	id, to, text string
	tries        int
}

// due is the condition on notifications n that it waits for a push at $1.
const due = `n.push_state IN ('` + notice.PushPending + `', '` + notice.PushSending +
	`') AND coalesce(n.push_after, '-infinity') <= $1`

// PushOrg pushes the notices of organisation orgID that wait at now, at
// most batch of them, oldest first, through m, with the organisation's
// channel access token (AC-47). A notice to a person without LINE linked
// stays in the app (AC-10), as does every notice of an organisation that
// has not connected LINE (AC-08); one older than MaxAge fails.
//
// It claims the notices in one transaction, sends them holding none, and
// records each outcome in a transaction of its own, only for a notice
// still claimed by this push. A notice LINE did not take this time waits
// and is tried again, up to MaxTries; one LINE refused fails. Once ctx
// ends it sends no more, still records what it sent, and leaves the rest
// claimed, to be claimed again after claimFor. A nil m pushes nothing; m
// without appURL is ErrNoAppURL.
func PushOrg(ctx context.Context, pool *db.AppPool, orgID string, m line.Messenger, appURL func(slug string) string,
	now time.Time) (Pushed, error) {
	return pushOrg(ctx, pool, orgID, m, appURL, fixed(now))
}

// recordFor bounds the recording of a push's outcomes, which goes on after
// ctx ends so that what LINE took is not sent again.
const recordFor = 10 * time.Second

// sent is a claimed notice and its push's answer.
type sent struct {
	job
	err error
}

// pushOrg is PushOrg with clock read for the claim and for each outcome.
func pushOrg(ctx context.Context, pool *db.AppPool, orgID string, m line.Messenger, appURL func(slug string) string,
	clock func() time.Time) (Pushed, error) {
	var p Pushed
	if m == nil {
		return p, nil
	}
	if appURL == nil {
		return p, fmt.Errorf("push organisation %s: %w", orgID, ErrNoAppURL)
	}
	var jobs []job
	var token string
	err := db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
		var err error
		jobs, token, err = claim(ctx, tx, appURL, clock(), &p)
		return err
	})
	if err != nil {
		return p, fmt.Errorf("push organisation %s: %w", orgID, err)
	}
	var out []sent
	for _, j := range jobs {
		if ctx.Err() != nil {
			break
		}
		var err error
		if j.text != "" {
			err = m.Push(ctx, token, j.to, j.id, j.text)
		}
		if err != nil && ctx.Err() != nil {
			// Cut short: whether LINE took it is unknown, so it stays
			// claimed and goes again, with the same retry key.
			break
		}
		out = append(out, sent{j, err})
	}
	err = recordEach(ctx, pool, orgID, out, clock, &p)
	return p, err
}

// recordEach records each outcome of out in a transaction of its own, at
// clock's time then, so that one it cannot record leaves the others
// recorded. It records after ctx ends, for at most recordFor, and returns
// every failure.
func recordEach(ctx context.Context, pool *db.AppPool, orgID string, out []sent, clock func() time.Time,
	p *Pushed) error {
	if len(out) == 0 {
		return nil
	}
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordFor)
	defer cancel()
	var errs []error
	for _, o := range out {
		if rctx.Err() != nil {
			errs = append(errs, fmt.Errorf("push organisation %s: record: %w", orgID, rctx.Err()))
			break
		}
		var state string
		err := db.InOrg(rctx, pool, orgID, func(tx pgx.Tx) error {
			var err error
			state, err = record(rctx, tx, o, clock())
			return err
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("push organisation %s: record: %w", orgID, err))
			continue
		}
		switch state {
		case "":
		case notice.PushSent:
			p.Sent++
		case notice.PushPending:
			p.Retrying++
		default:
			p.Failed++
		}
	}
	return errors.Join(errs...)
}

// claim settles the waiting notices of the organisation tx is scoped to
// that will not be pushed, claims up to batch of the rest, and returns
// their messages and the channel's token.
func claim(ctx context.Context, tx pgx.Tx, appURL func(string) string, now time.Time, p *Pushed) ([]job, string, error) {
	ch, err := line.GetChannel(ctx, tx)
	if errors.Is(err, line.ErrNoChannel) {
		n, err := settle(ctx, tx, notice.PushNoChannel, "true", now)
		p.NoChannel += n
		return nil, "", err
	}
	if err != nil {
		return nil, "", err
	}
	// Out of tries fails before the claim, so the claim never counts a try
	// past MaxTries, nor past the cap notifications_push_tries_check sets.
	n, err := settle(ctx, tx, notice.PushFailed, "(n.created_at <= $3 OR n.push_tries >= $4)", now,
		now.Add(-MaxAge), MaxTries)
	p.Failed += n
	if err != nil {
		return nil, "", err
	}
	n, err = settle(ctx, tx, notice.PushUnlinked,
		"NOT EXISTS (SELECT 1 FROM line_links k WHERE k.org_id = n.org_id AND k.person_id = n.person_id)", now)
	p.Unlinked += n
	if err != nil {
		return nil, "", err
	}
	o, err := org.Get(ctx, tx)
	if err != nil {
		return nil, "", err
	}
	s, err := org.GetSettings(ctx, tx)
	if err != nil {
		return nil, "", err
	}
	// The claim is a materialised CTE, so it runs once. As a subquery of
	// the UPDATE, a plan may run it again for each row updated, and each
	// run skips the rows already updated, so more than batch are claimed.
	rows, err := tx.Query(ctx, `
		WITH c AS MATERIALIZED (
		    SELECT n.id FROM notifications n WHERE `+due+` AND n.push_tries < $5
		    ORDER BY n.created_at, n.id LIMIT $4 FOR UPDATE SKIP LOCKED)
		UPDATE notifications n SET push_state = $2, push_tries = n.push_tries + 1, push_after = $3
		FROM c WHERE n.id = c.id
		RETURNING n.id::text`, now, notice.PushSending, now.Add(claimFor), batch, MaxTries)
	if err != nil {
		return nil, "", fmt.Errorf("claim notices: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, "", fmt.Errorf("claim notices: %w", err)
	}
	if len(ids) == 0 {
		return nil, "", nil
	}
	jobs, err := messages(ctx, tx, ids, s.DefaultLanguage, appURL(o.Slug))
	if err != nil {
		return nil, "", err
	}
	return jobs, ch.MessagingToken, nil
}

// settle moves the waiting notices for which cond, a fixed SQL condition
// on n with args after now and state as $3 on, holds to state, and returns
// how many it moved.
func settle(ctx context.Context, tx pgx.Tx, state, cond string, now time.Time, args ...any) (int, error) {
	tag, err := tx.Exec(ctx, `UPDATE notifications n SET push_state = $2, push_after = NULL
		WHERE `+due+` AND `+cond, append([]any{now, state}, args...)...)
	if err != nil {
		return 0, fmt.Errorf("settle notices as %s: %w", state, err)
	}
	return int(tag.RowsAffected()), nil
}

// messages returns the message of each claimed notice of ids, in lang,
// leading to the app at appURL.
func messages(ctx context.Context, tx pgx.Tx, ids []string, lang, appURL string) ([]job, error) {
	rows, err := tx.Query(ctx, `
		SELECT n.id::text, n.kind, n.push_tries, k.line_user_id, coalesce(n.shift_id::text, ''),
		       coalesce(t.code, ''), coalesce(s.shift_date::text, ''), coalesce(su.name, ''),
		       coalesce(r.unit_id::text, ''), coalesce(ru.name, ''), coalesce(to_char(r.month, 'YYYY-MM'), ''),
		       coalesce(rej.reason, ''), n.payload
		FROM notifications n
		JOIN line_links k ON k.org_id = n.org_id AND k.person_id = n.person_id
		LEFT JOIN shifts s ON s.org_id = n.org_id AND s.id = n.shift_id
		LEFT JOIN shift_types t ON t.org_id = s.org_id AND t.id = s.shift_type_id
		LEFT JOIN units su ON su.org_id = s.org_id AND su.id = s.unit_id
		LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
		LEFT JOIN units ru ON ru.org_id = r.org_id AND ru.id = r.unit_id
		LEFT JOIN LATERAL (
		    SELECT q.reason FROM trade_requests q JOIN listings l ON l.org_id = q.org_id AND l.id = q.listing_id
		    WHERE n.kind = 'trade.rejected' AND l.shift_id = n.shift_id AND q.requester_id = n.person_id
		      AND q.state = 'rejected'
		    ORDER BY q.closed_at DESC LIMIT 1) rej ON true
		WHERE n.id = ANY ($1::uuid[])
		ORDER BY n.created_at, n.id`, ids)
	if err != nil {
		return nil, fmt.Errorf("read notices to push: %w", err)
	}
	type row struct {
		job
		kind    notice.Kind
		a       about
		shift   shiftParts
		payload []byte
	}
	read, err := pgx.CollectRows(rows, func(cr pgx.CollectableRow) (row, error) {
		var r row
		err := cr.Scan(&r.id, &r.kind, &r.tries, &r.to, &r.a.ShiftID, &r.shift.Code, &r.shift.Date, &r.shift.Unit,
			&r.a.UnitID, &r.a.UnitName, &r.a.Month, &r.a.Reason, &r.payload)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("read notices to push: %w", err)
	}
	jobs := make([]job, 0, len(read))
	for _, r := range read {
		r.a.Shift = label(r.shift, lang)
		r.a.RosterChange = notice.RosterChangeOf(r.kind, r.payload)
		if r.kind == notice.KindDigest {
			if r.a.Digest, r.a.Total, err = digestShifts(ctx, tx, r.payload, lang); err != nil {
				return nil, err
			}
		}
		// A kind with no words, which no correct build queues, has no text,
		// and fails rather than send an empty message.
		r.job.text, _ = messageText(r.kind, lang, r.a, appURL)
		jobs = append(jobs, r.job)
	}
	return jobs, nil
}

// digestShifts returns the shifts a digest's payload names that are still
// there, each with its label in lang, in the payload's order, and how many
// listings it counted.
func digestShifts(ctx context.Context, tx pgx.Tx, payload []byte, lang string) ([]digestShift, int, error) {
	var p struct {
		ShiftIDs []string `json:"shiftIds"`
		Total    int      `json:"total"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil, 0, fmt.Errorf("read digest: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT s.id::text, t.code, s.shift_date::text, u.name
		FROM unnest($1::uuid[]) WITH ORDINALITY AS d(id, n)
		JOIN shifts s ON s.org_id = current_org_id() AND s.id = d.id
		JOIN shift_types t ON t.org_id = s.org_id AND t.id = s.shift_type_id
		JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		ORDER BY d.n`, p.ShiftIDs)
	if err != nil {
		return nil, 0, fmt.Errorf("read digest shifts: %w", err)
	}
	shifts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (digestShift, error) {
		var d digestShift
		var sp shiftParts
		err := row.Scan(&d.ID, &sp.Code, &sp.Date, &sp.Unit)
		d.Label = label(sp, lang)
		return d, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("read digest shifts: %w", err)
	}
	return shifts, p.Total, nil
}

// record writes claimed notice o's outcome at now, where the notice is
// still this push's claim, and returns its new state, or "" where it is
// not.
func record(ctx context.Context, tx pgx.Tx, o sent, now time.Time) (string, error) {
	state, after, pushedAt := notice.PushSent, (*time.Time)(nil), &now
	switch {
	case o.text == "":
		state = notice.PushFailed
	case o.err == nil:
	case errors.Is(o.err, line.ErrPushFailed) && o.tries < MaxTries:
		state = notice.PushPending
		t := now.Add(retryAfter(o.tries))
		after = &t
	default:
		state = notice.PushFailed
	}
	if state != notice.PushSent {
		pushedAt = nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notifications SET push_state = $3, push_after = $4, pushed_at = $5
		WHERE id = $1 AND push_state = $6 AND push_tries = $2`,
		o.id, o.tries, state, after, pushedAt, notice.PushSending)
	if err != nil {
		return "", fmt.Errorf("record push of notice %s: %w", o.id, err)
	}
	if tag.RowsAffected() == 0 {
		return "", nil
	}
	return state, nil
}
