package postgres

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"

	"hse-market/internal/orders/application"
	"hse-market/internal/orders/domain"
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

func (s *Store) List(ctx context.Context, userID shared.ID) ([]domain.OrderState, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, amount, description, status, created_at
		FROM orders WHERE user_id = $1 ORDER BY created_at DESC, id DESC
	`, userID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := make([]domain.OrderState, 0)
	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	return orders, rows.Err()
}

const orderByID = `
	SELECT id, user_id, amount, description, status, created_at
	FROM orders WHERE user_id = $1 AND id = $2
`

func (s *Store) Get(ctx context.Context, userID, id shared.ID) (domain.OrderState, error) {
	return scanOrder(s.db.QueryRowContext(ctx, orderByID, userID.String(), id.String()))
}

func (s *Store) InTransaction(ctx context.Context, run func(application.OrderTransaction) error) error {
	return dbadapter.InTransaction(ctx, s.db, func(tx *sql.Tx) error {
		return run(orderTransaction{tx})
	})
}

type orderTransaction struct {
	tx *sql.Tx
}

func (t orderTransaction) InsertOrder(ctx context.Context, state domain.OrderState) error {
	_, err := t.tx.ExecContext(ctx, `
		INSERT INTO orders (id, user_id, amount, description, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, state.ID.String(), state.UserID.String(), state.Amount.Kopecks(), state.Description, state.Status, state.CreatedAt)
	return err
}

func (t orderTransaction) EnqueuePayment(ctx context.Context, request contracts.PaymentRequested) error {
	return dbadapter.Enqueue(ctx, t.tx, request.EventID, contracts.PaymentRequestedTopic, request.OrderID, request)
}

func (t orderTransaction) LockOrder(ctx context.Context, userID, id shared.ID) (domain.Order, error) {
	state, err := scanOrder(t.tx.QueryRowContext(ctx, orderByID+" FOR UPDATE", userID.String(), id.String()))
	if err != nil {
		return domain.Order{}, err
	}
	return domain.RestoreOrder(state), nil
}

func (t orderTransaction) SaveStatus(ctx context.Context, state domain.OrderState) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE orders SET status = $1 WHERE id = $2`, state.Status, state.ID.String())
	return err
}

func scanOrder(row interface{ Scan(...any) error }) (domain.OrderState, error) {
	var state domain.OrderState
	var id, userID string
	var kopecks int64
	err := row.Scan(&id, &userID, &kopecks, &state.Description, &state.Status, &state.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OrderState{}, application.ErrOrderNotFound
	}
	if err != nil {
		return domain.OrderState{}, err
	}
	if state.ID, err = shared.ParseID(id); err != nil {
		return domain.OrderState{}, err
	}
	if state.UserID, err = shared.ParseID(userID); err != nil {
		return domain.OrderState{}, err
	}
	if state.Amount, err = shared.NewAmount(kopecks); err != nil {
		return domain.OrderState{}, err
	}
	return state, nil
}
