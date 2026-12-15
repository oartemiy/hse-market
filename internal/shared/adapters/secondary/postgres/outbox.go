package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"hse-market/internal/shared/delivery"
	"hse-market/internal/shared/domain"
)

type Outbox struct {
	db *sql.DB
}

func NewOutbox(db *sql.DB) *Outbox {
	return &Outbox{db: db}
}

func Enqueue(ctx context.Context, tx *sql.Tx, id domain.ID, topic string, key domain.ID, event any) error {
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO outbox (id, topic, message_key, payload) VALUES ($1, $2, $3, $4)
	`, id.String(), topic, key.String(), string(body))
	return err
}

func (o *Outbox) DeliverNext(ctx context.Context, publish func(context.Context, delivery.Message) error) (bool, error) {
	var delivered bool
	err := InTransaction(ctx, o.db, func(tx *sql.Tx) error {
		var id string
		var message delivery.Message
		err := tx.QueryRowContext(ctx, `
			SELECT id, topic, message_key, payload FROM outbox
			ORDER BY created_at, id LIMIT 1 FOR UPDATE SKIP LOCKED
		`).Scan(&id, &message.Topic, &message.Key, &message.Body)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := publish(ctx, message); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM outbox WHERE id = $1`, id); err != nil {
			return err
		}
		delivered = true
		return nil
	})
	return delivered && err == nil, err
}
