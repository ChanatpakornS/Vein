package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// InSavepoint runs write in a savepoint of tx. It releases the savepoint if
// write succeeds and rolls it back if write fails, so that statements the
// database refuses undo only themselves: tx stays usable, with everything
// done in it before, and write's error is returned. Stores run each write
// they may refuse this way, so a refusal never costs the caller its
// transaction.
//
// If the savepoint cannot be taken, released or rolled back, the error says
// so, as tx may then be unusable. A failed rollback is returned as itself,
// with write's error in its text only, so that no error of write's, such as a
// store's refusal, ErrNotFound or pgx.ErrNoRows, still matches and makes a
// transaction that may be dead read as a clean refusal.
func InSavepoint(ctx context.Context, tx pgx.Tx, write func(sp pgx.Tx) error) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("savepoint: %w", err)
	}
	if err := write(sp); err != nil {
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return fmt.Errorf("roll back to savepoint after %v: %w", err, rbErr)
		}
		return err
	}
	if err := sp.Commit(ctx); err != nil {
		return fmt.Errorf("release savepoint: %w", err)
	}
	return nil
}
