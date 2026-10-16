package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
)

// Lifetimes and limits of sign-in.
const (
	// SessionLifetime is how long a session lasts after sign-in.
	SessionLifetime = 14 * 24 * time.Hour
	// CodeLifetime is how long a one-time code can be used after the invite.
	CodeLifetime = 72 * time.Hour
	// MaxFailedAttempts wrong secrets in a row lock a person's sign-in for
	// LockoutDuration.
	MaxFailedAttempts = 10
	LockoutDuration   = 15 * time.Minute
)

// maxSecretBytes is the most bytes of a typed secret the store hashes: the
// longest password CheckPassword lets through, MaxPasswordLength characters
// of utf8.UTFMax bytes each. No password or code is longer, so a longer
// secret is wrong without being hashed, and cannot make a sign-in cost more
// than a password's.
const maxSecretBytes = MaxPasswordLength * utf8.UTFMax

// hashable returns secret if it is no longer than maxSecretBytes, and "",
// which no stored hash matches, if it is. The store hashes or wastes only
// what hashable returns, so an over-long secret costs one hash of nothing,
// the same time a wrong password takes, and reads as one.
func hashable(secret string) (string, bool) {
	if len(secret) > maxSecretBytes {
		return "", false
	}
	return secret, true
}

// Errors returned by the store, besides db.ErrNotFound.
var (
	// ErrInvalidCredentials reports a sign-in that does not match: an
	// unknown staff ID, a wrong, used or expired code, a wrong password, a
	// person with no password yet, or an inactive person, alike.
	ErrInvalidCredentials = errors.New("staff ID or secret is wrong")
	// ErrLocked reports a sign-in refused because of too many failed
	// attempts. The error is a *LockedError, which says until when.
	ErrLocked = errors.New("too many failed sign-in attempts")
	// ErrNoSession reports a token that names no live session.
	ErrNoSession = errors.New("no session")
	// ErrInactive reports a person who is not active.
	ErrInactive = errors.New("the person is not active")
)

// LockedError is ErrLocked with the time the lock ends.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string     { return ErrLocked.Error() }
func (e *LockedError) Is(err error) bool { return err == ErrLocked }

// Session is a new session. Token goes in the cookie and is never stored.
type Session struct {
	ID        string
	PersonID  string
	Token     string
	ExpiresAt time.Time
}

// Principal is the person a live session belongs to.
type Principal struct {
	SessionID   string
	PersonID    string
	StaffID     string
	Name        string
	PasswordSet bool
}

// LogValue logs a principal as its session's and person's internal IDs only,
// never the person's staff ID or name.
func (p Principal) LogValue() slog.Value {
	return slog.GroupValue(slog.String("session", p.SessionID), slog.String("person", p.PersonID))
}

// Invite gives person personID of the organisation tx is scoped to a new
// one-time code, valid for CodeLifetime from now, and returns it as people
// type it. It replaces any earlier code and clears a lock. The code is
// stored only as h's hash. A person who is not the organisation's returns an
// error wrapping db.ErrNotFound, and one who is not active, ErrInactive.
func Invite(ctx context.Context, tx pgx.Tx, h Hasher, personID string, now time.Time) (code string, expiresAt time.Time, err error) {
	if err := db.CheckID(personID); err != nil {
		return "", time.Time{}, fmt.Errorf("invite: person: %w", err)
	}
	var active bool
	err = tx.QueryRow(ctx, "SELECT active FROM persons WHERE id = $1", personID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, fmt.Errorf("invite: person %q: %w", personID, db.ErrNotFound)
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("invite: %w", err)
	}
	if !active {
		return "", time.Time{}, fmt.Errorf("invite: %w", ErrInactive)
	}
	code, err = NewCode()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("invite: %w", err)
	}
	normal, _ := NormalizeCode(code)
	hash, err := h.Hash(normal)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("invite: %w", err)
	}
	expiresAt = now.Add(CodeLifetime)
	if err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO credentials (person_id, code_hash, code_expires_at) VALUES ($1, $2, $3)
			ON CONFLICT (org_id, person_id) DO UPDATE
			SET code_hash = EXCLUDED.code_hash, code_expires_at = EXCLUDED.code_expires_at,
			    failed_attempts = 0, locked_until = NULL`,
			personID, hash, expiresAt)
		return writeError(err)
	}); err != nil {
		return "", time.Time{}, fmt.Errorf("invite: %w", err)
	}
	return code, expiresAt, nil
}

// SignInWithCode signs in, the first time or after a new invite, the person
// of the organisation tx is scoped to whose staff ID is staffID, with the
// one-time code they were given. It uses the code up, clears their password,
// ends their other sessions, and returns a new session: the person then has
// to set a password (AC-09).
//
// A sign-in that does not match returns ErrInvalidCredentials and counts a
// failed attempt in tx, and a locked one returns a *LockedError: commit tx
// after either, to keep the count. Neither error says which part was wrong.
// A code longer than maxSecretBytes is refused, and counted, without being
// hashed.
func SignInWithCode(ctx context.Context, tx pgx.Tx, h Hasher, staffID, code string, now time.Time) (Session, error) {
	secret, ok := hashable(code)
	c, err := lockCredentials(ctx, tx, h, staffID, secret, now)
	if err != nil {
		return Session{}, fmt.Errorf("sign in with code: %w", err)
	}
	normal := ""
	if ok {
		normal, ok = NormalizeCode(secret)
	}
	valid := ok && c.codeHash != nil && now.Before(*c.codeExpiresAt)
	if valid {
		if valid, err = h.Verify(normal, *c.codeHash); err != nil {
			return Session{}, fmt.Errorf("sign in with code: %w", err)
		}
	} else {
		h.Waste(secret)
	}
	if !valid {
		return Session{}, fmt.Errorf("sign in with code: %w", c.fail(ctx, tx, now))
	}
	if _, err := tx.Exec(ctx, `
		UPDATE credentials SET code_hash = NULL, code_expires_at = NULL, password_hash = NULL,
		       failed_attempts = 0, locked_until = NULL
		WHERE person_id = $1`, c.personID); err != nil {
		return Session{}, fmt.Errorf("sign in with code: %w", err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE person_id = $1", c.personID); err != nil {
		return Session{}, fmt.Errorf("sign in with code: %w", err)
	}
	s, err := newSession(ctx, tx, c.personID, now)
	if err != nil {
		return Session{}, fmt.Errorf("sign in with code: %w", err)
	}
	return s, nil
}

// SignIn signs in the person of the organisation tx is scoped to whose staff
// ID is staffID, with their password, and returns a new session. Refusals are
// as for SignInWithCode: commit tx after one to keep the count. A password
// longer than any password can be in bytes is refused, and counted, as a
// wrong one, without being hashed.
func SignIn(ctx context.Context, tx pgx.Tx, h Hasher, staffID, password string, now time.Time) (Session, error) {
	secret, ok := hashable(password)
	c, err := lockCredentials(ctx, tx, h, staffID, secret, now)
	if err != nil {
		return Session{}, fmt.Errorf("sign in: %w", err)
	}
	valid := false
	if ok && c.passwordHash != nil {
		if valid, err = h.Verify(secret, *c.passwordHash); err != nil {
			return Session{}, fmt.Errorf("sign in: %w", err)
		}
	} else {
		h.Waste(secret)
	}
	if !valid {
		return Session{}, fmt.Errorf("sign in: %w", c.fail(ctx, tx, now))
	}
	if _, err := tx.Exec(ctx,
		"UPDATE credentials SET failed_attempts = 0, locked_until = NULL WHERE person_id = $1", c.personID); err != nil {
		return Session{}, fmt.Errorf("sign in: %w", err)
	}
	s, err := newSession(ctx, tx, c.personID, now)
	if err != nil {
		return Session{}, fmt.Errorf("sign in: %w", err)
	}
	return s, nil
}

// SetPassword sets the password of p's person, in the organisation tx is
// scoped to, and ends their other sessions. A person who has a password must
// give it as current; one who signed in with a code has none, and current is
// ignored. A password CheckPassword refuses returns its error.
//
// p's session must still be live at now once the person's credentials are
// locked, or SetPassword returns ErrNoSession: a sign-in with a new code that
// ended it first wins. A wrong current password, or one too long to be any
// password, which is not hashed, returns ErrInvalidCredentials and counts a
// failed attempt toward the same lock as SignIn, and a locked person gets a
// *LockedError: commit tx after either, to keep the count.
func SetPassword(ctx context.Context, tx pgx.Tx, h Hasher, p Principal, current, password string, now time.Time) error {
	if err := CheckPassword(password, p.StaffID); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if db.CheckID(p.PersonID) != nil || db.CheckID(p.SessionID) != nil {
		return fmt.Errorf("set password: %w", ErrNoSession)
	}
	c := credentialsRow{personID: p.PersonID}
	err := tx.QueryRow(ctx,
		"SELECT password_hash, failed_attempts, locked_until FROM credentials WHERE person_id = $1 FOR UPDATE",
		p.PersonID).Scan(&c.passwordHash, &c.failed, &c.lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("set password: %w", ErrNoSession)
	}
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	// Read after the lock, so a sign-in with a new code that ended the
	// session while this waited is seen.
	var live bool
	if err := tx.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM sessions WHERE id = $1 AND person_id = $2 AND expires_at > $3)",
		p.SessionID, p.PersonID, now).Scan(&live); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if !live {
		return fmt.Errorf("set password: %w", ErrNoSession)
	}
	secret, ok := hashable(current)
	if err := c.checkLock(h, secret, now); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if c.passwordHash != nil {
		if ok {
			if ok, err = h.Verify(secret, *c.passwordHash); err != nil {
				return fmt.Errorf("set password: %w", err)
			}
		} else {
			h.Waste(secret)
		}
		if !ok {
			return fmt.Errorf("set password: %w", c.fail(ctx, tx, now))
		}
	}
	hash, err := h.Hash(password)
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if _, err := tx.Exec(ctx,
		"UPDATE credentials SET password_hash = $2, failed_attempts = 0, locked_until = NULL WHERE person_id = $1",
		p.PersonID, hash); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE person_id = $1 AND id <> $2", p.PersonID, p.SessionID); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	return nil
}

// Lookup returns the principal of the live session token names, in the
// organisation tx is scoped to. A token that is malformed, unknown, expired,
// another organisation's, or whose person is not active returns
// ErrNoSession; a malformed one never reaches the database.
func Lookup(ctx context.Context, tx pgx.Tx, token string, now time.Time) (Principal, error) {
	hash, ok := TokenHash(token)
	if !ok {
		return Principal{}, ErrNoSession
	}
	var p Principal
	err := tx.QueryRow(ctx, `
		SELECT s.id::text, p.id::text, p.staff_id, p.name, c.password_hash IS NOT NULL
		FROM sessions s
		JOIN persons p ON p.org_id = s.org_id AND p.id = s.person_id
		LEFT JOIN credentials c ON c.org_id = p.org_id AND c.person_id = p.id
		WHERE s.token_hash = $1 AND s.expires_at > $2 AND p.active`, hash, now,
	).Scan(&p.SessionID, &p.PersonID, &p.StaffID, &p.Name, &p.PasswordSet)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrNoSession
	}
	if err != nil {
		return Principal{}, fmt.Errorf("look up session: %w", err)
	}
	return p, nil
}

// SignOut ends session sessionID of the organisation tx is scoped to. Ending
// a session that has already ended is not an error.
func SignOut(ctx context.Context, tx pgx.Tx, sessionID string) error {
	if err := db.CheckID(sessionID); err != nil {
		return nil
	}
	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE id = $1", sessionID); err != nil {
		return fmt.Errorf("sign out: %w", err)
	}
	return nil
}

// EndSessions ends every session of person personID in the organisation tx
// is scoped to, as deactivating them does (AC-05), so reactivating them later
// brings none back. Like SignOut, it is not an error that there are none, or
// that personID names no one.
func EndSessions(ctx context.Context, tx pgx.Tx, personID string) error {
	if err := db.CheckID(personID); err != nil {
		return nil
	}
	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE person_id = $1", personID); err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}
	return nil
}

// credentialsRow is a person's credentials, locked for a sign-in.
type credentialsRow struct {
	personID      string
	passwordHash  *string
	codeHash      *string
	codeExpiresAt *time.Time
	failed        int
	lockedUntil   *time.Time
}

// checkLock returns a *LockedError if c's sign-in is locked at now, after
// spending a hash's time on secret, so a locked person's attempt answers no
// sooner than a wrong one and does not show that the staff ID exists.
func (c credentialsRow) checkLock(h Hasher, secret string, now time.Time) error {
	if c.lockedUntil != nil && now.Before(*c.lockedUntil) {
		h.Waste(secret)
		return &LockedError{Until: *c.lockedUntil}
	}
	return nil
}

// lockCredentials returns, locked until tx ends, the credentials of the
// active person of the organisation tx is scoped to whose staff ID is
// staffID, compared as people.StaffIDKey compares them. The query names the
// organisation as well as leaving it to row-level security, so a role that
// bypasses the policy reaches no other organisation's person. The row is
// locked so concurrent attempts are counted one after another, and the
// person's row is share-locked, so an attempt that meets a deactivation in
// flight waits for it, then reads the person again and finds them inactive
// (AC-05): no session is made after the deactivation ended theirs. A
// staff ID that names no active person with credentials returns
// ErrInvalidCredentials after spending a hash's time on secret, which
// callers pass through hashable first, and a locked person a *LockedError
// after spending the same.
func lockCredentials(ctx context.Context, tx pgx.Tx, h Hasher, staffID, secret string, now time.Time) (credentialsRow, error) {
	staffID, err := people.CleanStaffID(staffID)
	if err != nil {
		h.Waste(secret)
		return credentialsRow{}, ErrInvalidCredentials
	}
	var c credentialsRow
	err = tx.QueryRow(ctx, `
		SELECT c.person_id::text, c.password_hash, c.code_hash, c.code_expires_at, c.failed_attempts, c.locked_until
		FROM persons p JOIN credentials c ON c.org_id = p.org_id AND c.person_id = p.id
		WHERE p.org_id = current_org_id() AND p.staff_id_key = $1 AND p.active
		FOR UPDATE OF c FOR SHARE OF p`, people.StaffIDKey(staffID),
	).Scan(&c.personID, &c.passwordHash, &c.codeHash, &c.codeExpiresAt, &c.failed, &c.lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		h.Waste(secret)
		return credentialsRow{}, ErrInvalidCredentials
	}
	if err != nil {
		return credentialsRow{}, err
	}
	if err := c.checkLock(h, secret, now); err != nil {
		return credentialsRow{}, err
	}
	return c, nil
}

// fail counts a failed attempt, locking the person's sign-in once there are
// MaxFailedAttempts in a row, and returns the error for the attempt.
func (c credentialsRow) fail(ctx context.Context, tx pgx.Tx, now time.Time) error {
	failed, lockedUntil := c.failed+1, (*time.Time)(nil)
	if failed >= MaxFailedAttempts {
		until := now.Add(LockoutDuration)
		failed, lockedUntil = 0, &until
	}
	if _, err := tx.Exec(ctx,
		"UPDATE credentials SET failed_attempts = $2, locked_until = $3 WHERE person_id = $1",
		c.personID, failed, lockedUntil); err != nil {
		return err
	}
	return ErrInvalidCredentials
}

// newSession stores a new session for person personID and returns it.
func newSession(ctx context.Context, tx pgx.Tx, personID string, now time.Time) (Session, error) {
	token, hash, err := NewToken()
	if err != nil {
		return Session{}, err
	}
	s := Session{PersonID: personID, Token: token, ExpiresAt: now.Add(SessionLifetime)}
	if err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		return writeError(sp.QueryRow(ctx,
			"INSERT INTO sessions (person_id, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4) RETURNING id::text",
			personID, hash, now, s.ExpiresAt,
		).Scan(&s.ID))
	}); err != nil {
		return Session{}, err
	}
	return s, nil
}

// writeError returns the package's error for a write that one of the
// credentials or sessions constraints refused, nil for nil, and err itself
// for any other failure, which callers log and never show. Each refusal
// comes only if the person, or their organisation, was deleted after the
// read that found them.
func writeError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.ConstraintViolated(err, "credentials_person_fk"), db.ConstraintViolated(err, "sessions_person_fk"):
		return fmt.Errorf("person: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "credentials_org_id_fkey"), db.ConstraintViolated(err, "sessions_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
