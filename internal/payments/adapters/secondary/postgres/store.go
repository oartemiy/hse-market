package postgres

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"

	"hse-market/internal/payments/application"
	"hse-market/internal/payments/domain"
	dbadapter "hse-market/internal/shared/adapters/secondary/postgres"
	"hse-market/internal/shared/contracts"
	shared "hse-market/internal/shared/domain"
)

//go:embed schema.sql
var schema string

type Store struct {
	db *sql.DB
}

func New(ctx context.Context, db *sql.DB) (*Store, error) {
	if err := dbadapter.Migrate(ctx, db, schema); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) InsertAccount(ctx context.Context, state domain.AccountState) error {
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (id, user_id, balance) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO NOTHING
	`, state.ID.String(), state.UserID.String(), state.Balance)
	if err != nil {
		return err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 0 {
		return application.ErrAccountExists
	}
	return nil
}

const accountByUser = `SELECT id, user_id, balance FROM accounts WHERE user_id = $1`

func (s *Store) GetAccount(ctx context.Context, userID shared.ID) (domain.AccountState, error) {
	return scanAccount(s.db.QueryRowContext(ctx, accountByUser, userID.String()))
}

func (s *Store) SavePaymentRequest(ctx context.Context, request contracts.PaymentRequested) error {
	// Keep the first request for this order, even if a duplicate has another event ID.
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO payment_inbox (order_id, event_id, user_id, amount)
		VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING
	`, request.OrderID.String(), request.EventID.String(), request.UserID.String(), request.Amount)
	return err
}

func (s *Store) InTransaction(ctx context.Context, run func(application.PaymentTransaction) error) error {
	return dbadapter.InTransaction(ctx, s.db, func(tx *sql.Tx) error {
		return run(paymentTransaction{tx})
	})
}

type paymentTransaction struct {
	tx *sql.Tx
}

func (t paymentTransaction) LockAccount(ctx context.Context, userID shared.ID) (domain.Account, error) {
	state, err := scanAccount(t.tx.QueryRowContext(ctx, accountByUser+" FOR UPDATE", userID.String()))
	if err != nil {
		return domain.Account{}, err
	}
	return domain.RestoreAccount(state), nil
}

func (t paymentTransaction) SaveBalance(ctx context.Context, state domain.AccountState) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE accounts SET balance = $1 WHERE id = $2`, state.Balance, state.ID.String())
	return err
}

func (t paymentTransaction) LockNextPayment(ctx context.Context) (contracts.PaymentRequested, bool, error) {
	var request contracts.PaymentRequested
	var eventID, orderID, userID string
	err := t.tx.QueryRowContext(ctx, `
		SELECT event_id, order_id, user_id, amount
		FROM payment_inbox WHERE processed_at IS NULL
		ORDER BY received_at, order_id LIMIT 1 FOR UPDATE SKIP LOCKED
	`).Scan(&eventID, &orderID, &userID, &request.Amount)
	if errors.Is(err, sql.ErrNoRows) {
		return request, false, nil
	}
	if err != nil {
		return request, false, err
	}
	if request.EventID, err = shared.ParseID(eventID); err != nil {
		return request, false, err
	}
	if request.OrderID, err = shared.ParseID(orderID); err != nil {
		return request, false, err
	}
	if request.UserID, err = shared.ParseID(userID); err != nil {
		return request, false, err
	}
	return request, true, nil
}

func (t paymentTransaction) MarkPaymentProcessed(ctx context.Context, orderID shared.ID) error {
	_, err := t.tx.ExecContext(ctx, `
		UPDATE payment_inbox SET processed_at = clock_timestamp() WHERE order_id = $1
	`, orderID.String())
	return err
}

func (t paymentTransaction) EnqueueResult(ctx context.Context, result contracts.PaymentCompleted) error {
	return dbadapter.Enqueue(ctx, t.tx, result.EventID, contracts.PaymentCompletedTopic, result.OrderID, result)
}

func scanAccount(row *sql.Row) (domain.AccountState, error) {
	var state domain.AccountState
	var id, userID string
	err := row.Scan(&id, &userID, &state.Balance)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AccountState{}, application.ErrAccountNotFound
	}
	if err != nil {
		return domain.AccountState{}, err
	}
	if state.ID, err = shared.ParseID(id); err != nil {
		return domain.AccountState{}, err
	}
	if state.UserID, err = shared.ParseID(userID); err != nil {
		return domain.AccountState{}, err
	}
	return state, nil
}
