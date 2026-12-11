package builder

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ReadOnlyProbe executes sql (really executes it) in the transaction
// validation uses, to prove that transaction cannot write.
func (a *API) ReadOnlyProbe(ctx context.Context, user, sql string) error {
	return a.readOnlyTx(ctx, user, func(tx pgx.Tx, _ string) error {
		_, err := tx.Exec(ctx, sql)
		return err
	})
}
