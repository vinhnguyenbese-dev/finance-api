package repository

// This file is written by hand; sqlc only overwrites the files it generates.

import (
	"context"
	"database/sql"
	"fmt"
)

// InTx runs fn inside one database transaction. Every query fn makes through
// q is committed together, or rolled back together when fn returns an error.
func InTx(ctx context.Context, db *sql.DB, fn func(q *Queries) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	// Rollback after Commit is a no-op (it returns sql.ErrTxDone), so this
	// defer is safe on the happy path and undoes everything on any early return.
	defer tx.Rollback()

	if err := fn(New(tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
