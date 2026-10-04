package testdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// The assertions below read what an error tells its caller, for the store
// tests of every package.

// SQLState reports whether err wraps a PostgreSQL error with the given
// SQLSTATE.
func SQLState(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

// Violated reports whether err wraps a PostgreSQL error with the given
// SQLSTATE raised by the named constraint or unique index (see
// db.ConstraintViolated).
func Violated(err error, code, constraint string) bool {
	return SQLState(err, code) && db.ConstraintViolated(err, constraint)
}

// RowLevelSecurityRefused reports whether err is PostgreSQL refusing a row
// under a row-level security policy. 42501 alone also means a missing
// privilege, so the message must name row-level security.
func RowLevelSecurityRefused(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501" && strings.Contains(pgErr.Message, "row-level security")
}

// DescribeError renders everything err tells its caller, the fields of the
// PostgreSQL error it wraps among them, in lower case and with id, in any
// case, replaced by a placeholder, so two errors can be compared apart from
// the ID they name.
func DescribeError(err error, id string) string {
	if err == nil {
		return "<nil>"
	}
	s := err.Error()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		s = fmt.Sprintf("%s | code=%s severity=%s message=%q detail=%q hint=%q schema=%q table=%q column=%q constraint=%q where=%q",
			s, pgErr.Code, pgErr.Severity, pgErr.Message, pgErr.Detail, pgErr.Hint,
			pgErr.SchemaName, pgErr.TableName, pgErr.ColumnName, pgErr.ConstraintName, pgErr.Where)
	}
	return strings.ReplaceAll(strings.ToLower(s), strings.ToLower(id), "<id>")
}

// NoDatabaseError fails the test if err passes a PostgreSQL error on, whose
// detail may repeat a row's values, such as a name or a staff ID.
func NoDatabaseError(t *testing.T, err error) {
	t.Helper()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		t.Errorf("error %v passes the database's error on (SQLSTATE %s)", err, pgErr.Code)
	}
}

// ErrSavepointRollback is what the savepoints of a DeadRollbackTx return from
// Rollback, wrapping the error of the real rollback.
var ErrSavepointRollback = errors.New("testdb: the savepoint could not be rolled back")

// DeadRollbackTx is a real transaction whose savepoints cannot be rolled
// back: a savepoint's Rollback closes the transaction's connection, then runs
// the real ROLLBACK TO SAVEPOINT, which fails, as when the connection drops
// at that moment, and returns an error wrapping ErrSavepointRollback. The
// transaction is then over. Everything else is the real transaction.
type DeadRollbackTx struct {
	pgx.Tx
	st *rollbackState
}

// rollbackState is shared by a DeadRollbackTx and the savepoints it begins.
type rollbackState struct {
	rollbacks  int   // savepoint rollbacks attempted
	fixtureErr error // a rollback did not go as DeadRollbackTx says
}

// NewDeadRollbackTx returns tx with savepoints that cannot be rolled back.
func NewDeadRollbackTx(tx pgx.Tx) DeadRollbackTx {
	return DeadRollbackTx{Tx: tx, st: &rollbackState{}}
}

// Begin begins a savepoint of the real transaction that cannot be rolled
// back.
func (tx DeadRollbackTx) Begin(ctx context.Context) (pgx.Tx, error) {
	sp, err := tx.Tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return deadRollbackSavepoint{Tx: sp, st: tx.st}, nil
}

// Rollbacks returns how many times a savepoint's Rollback was called: 0 if
// the call under test never reached a savepoint, or never rolled one back.
func (tx DeadRollbackTx) Rollbacks() int { return tx.st.rollbacks }

// FixtureErr returns an error if a savepoint's rollback did not go as
// DeadRollbackTx says, as when the connection would not close, or the real
// rollback succeeded on it; the test then proves nothing about a failed
// rollback.
func (tx DeadRollbackTx) FixtureErr() error { return tx.st.fixtureErr }

type deadRollbackSavepoint struct {
	pgx.Tx
	st *rollbackState
}

func (sp deadRollbackSavepoint) Rollback(ctx context.Context) error {
	sp.st.rollbacks++
	if err := sp.Tx.Conn().Close(ctx); err != nil {
		sp.st.fixtureErr = fmt.Errorf("close the connection: %w", err)
	}
	err := sp.Tx.Rollback(ctx)
	if err == nil {
		sp.st.fixtureErr = errors.New("the savepoint rolled back on a closed connection")
		return ErrSavepointRollback
	}
	return fmt.Errorf("%w: %w", ErrSavepointRollback, err)
}
