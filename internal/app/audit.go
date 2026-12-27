package app

import (
	"context"

	"go-todo/internal/store"
)

// inTx commits everything fn writes, or nothing. Record audit events inside fn
// so that a change and its history cannot diverge.
func (a *App) inTx(ctx context.Context, fn func(*store.Queries) error) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // Commit 後の ErrTxDone は無視する。
	if err := fn(a.queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}
