package postgres

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"

	_ "github.com/lib/pq"
)

//go:embed outbox.sql
var outboxSchema string

func InTransaction(ctx context.Context, db *sql.DB, run func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := run(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func Migrate(ctx context.Context, db *sql.DB, schema string) error {
	return InTransaction(ctx, db, func(tx *sql.Tx) error {
		// Serialize schema initialization across replicas of the same service.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(814771)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, outboxSchema); err != nil {
			return fmt.Errorf("outbox schema: %w", err)
		}
		if _, err := tx.ExecContext(ctx, schema); err != nil {
			return fmt.Errorf("service schema: %w", err)
		}
		return nil
	})
}
