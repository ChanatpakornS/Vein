package line

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// RequestLifetime is how long a person has to come back from LINE's consent
// screen.
const RequestLifetime = 10 * time.Minute

// Errors returned by the store, besides db.ErrNotFound.
var (
	// ErrUnknownState reports a return from LINE whose state names no live
	// request of the session: unknown, used, expired or another session's.
	ErrUnknownState = errors.New("no link request matches")
	// ErrAlreadyLinked reports a LINE account linked to another person of
	// the organisation.
	ErrAlreadyLinked = errors.New("this LINE account is linked to another person")
)

// Request is a consented link request, claimed on the person's return.
type Request struct {
	PersonID    string
	ConsentedAt time.Time
	// Nonce is the nonce issued for the request, which LINE's ID token for
	// the person's answer must carry (AC-69).
	Nonce string
}

// Nonce returns the nonce Vein issues for the link request whose state is
// state. LINE puts it in the ID token it issues for the person's answer,
// and the callback refuses a token without it (AC-69), so a token LINE
// issued for another request, or another person's, links no one. It is
// derived from the state, which is random, works once, and only for the
// session that consented, so the request stores nothing more; the state
// and the nonce travel together in the consent screen's address.
func Nonce(state string) string {
	sum := sha256.Sum256([]byte("vein-line-nonce:" + state))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Begin records, in the organisation tx is scoped to, that person personID,
// signed in with session sessionID, consented at now to link LINE, and
// returns the state to send to LINE, which only this session can use, once,
// within RequestLifetime. It deletes the session's earlier requests, so
// only the latest state is live. A person or session that is not the
// organisation's returns an error wrapping db.ErrNotFound.
func Begin(ctx context.Context, tx pgx.Tx, personID, sessionID string, now time.Time) (string, error) {
	for _, id := range []string{personID, sessionID} {
		if err := db.CheckID(id); err != nil {
			return "", fmt.Errorf("begin LINE link: %w", err)
		}
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("begin LINE link: %w", err)
	}
	state := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(state))
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		if _, err := sp.Exec(ctx, "DELETE FROM line_link_requests WHERE session_id = $1", sessionID); err != nil {
			return err
		}
		_, err := sp.Exec(ctx, `
			INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at)
			VALUES ($1, $2, $3, $4, $5)`, personID, sessionID, sum[:], now, now.Add(RequestLifetime))
		return writeError(err)
	})
	if err != nil {
		return "", fmt.Errorf("begin LINE link: %w", err)
	}
	return state, nil
}

// Claim finds and deletes the request state names for session sessionID in
// the organisation tx is scoped to, and returns it with its nonce. A state
// that is malformed, unknown, used, expired at now, or another session's
// returns ErrUnknownState. Once the claim commits, the request cannot be
// claimed again, so a refused answer from LINE cannot be retried with
// another.
func Claim(ctx context.Context, tx pgx.Tx, sessionID, state string, now time.Time) (Request, error) {
	if db.CheckID(sessionID) != nil || len(state) != base64.RawURLEncoding.EncodedLen(32) {
		return Request{}, ErrUnknownState
	}
	sum := sha256.Sum256([]byte(state))
	var r Request
	err := tx.QueryRow(ctx, `
		DELETE FROM line_link_requests
		WHERE state_hash = $1 AND session_id = $2 AND expires_at > $3
		RETURNING person_id::text, consented_at`, sum[:], sessionID, now,
	).Scan(&r.PersonID, &r.ConsentedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Request{}, ErrUnknownState
	}
	if err != nil {
		return Request{}, fmt.Errorf("claim LINE link request: %w", err)
	}
	r.Nonce = Nonce(state)
	return r, nil
}

// Link records, in the organisation tx is scoped to, that person personID's
// LINE user ID is userID, consented to at consentedAt and linked at now,
// replacing any earlier link of theirs. It returns the consent time of the
// link it replaced, or the zero time for a first link. A LINE account
// another person of the organisation has linked returns ErrAlreadyLinked.
// It writes in a savepoint, so a refusal leaves tx usable.
func Link(ctx context.Context, tx pgx.Tx, personID, userID string, consentedAt, now time.Time) (time.Time, error) {
	if err := db.CheckID(personID); err != nil {
		return time.Time{}, fmt.Errorf("link LINE: %w", err)
	}
	if !userIDFormat.MatchString(userID) {
		return time.Time{}, fmt.Errorf("link LINE: %w", ErrExchange)
	}
	var replaced time.Time
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		// The earlier link is locked, so a concurrent relink waits and
		// reports the consent this one leaves.
		err := sp.QueryRow(ctx, "SELECT consented_at FROM line_links WHERE person_id = $1 FOR UPDATE", personID).Scan(&replaced)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = sp.Exec(ctx, `
			INSERT INTO line_links (person_id, line_user_id, consented_at, linked_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT (org_id, person_id) DO UPDATE
			SET line_user_id = EXCLUDED.line_user_id, consented_at = EXCLUDED.consented_at, linked_at = EXCLUDED.linked_at`,
			personID, userID, consentedAt, now)
		return writeError(err)
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("link LINE: %w", err)
	}
	return replaced, nil
}

// Unlink removes person personID's link in the organisation tx is scoped
// to, and reports whether there was one.
func Unlink(ctx context.Context, tx pgx.Tx, personID string) (bool, error) {
	if db.CheckID(personID) != nil {
		return false, nil
	}
	tag, err := tx.Exec(ctx, "DELETE FROM line_links WHERE person_id = $1", personID)
	if err != nil {
		return false, fmt.Errorf("unlink LINE: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// ClearLinks removes every LINE link of the organisation tx is scoped to,
// as when it changes its login channel, whose provider the links' user IDs
// belong to, and returns how many it removed.
func ClearLinks(ctx context.Context, tx pgx.Tx) (int64, error) {
	tag, err := tx.Exec(ctx, "DELETE FROM line_links")
	if err != nil {
		return 0, fmt.Errorf("clear LINE links: %w", err)
	}
	return tag.RowsAffected(), nil
}

// Linked reports whether person personID has LINE linked, in the
// organisation tx is scoped to.
func Linked(ctx context.Context, tx pgx.Tx, personID string) (bool, error) {
	if db.CheckID(personID) != nil {
		return false, nil
	}
	var linked bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM line_links WHERE person_id = $1)", personID).Scan(&linked); err != nil {
		return false, fmt.Errorf("LINE linked: %w", err)
	}
	return linked, nil
}

// writeError returns the package's error for a write the LINE tables'
// constraints refused, nil for nil, and err itself for any other failure,
// which callers log and never show.
func writeError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.ConstraintViolated(err, "line_links_user_unique"):
		return ErrAlreadyLinked
	case db.ConstraintViolated(err, "line_links_person_fk"), db.ConstraintViolated(err, "line_link_requests_person_fk"):
		return fmt.Errorf("person: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "line_link_requests_session_fk"):
		return fmt.Errorf("session: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "line_links_org_id_fkey"), db.ConstraintViolated(err, "line_link_requests_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
