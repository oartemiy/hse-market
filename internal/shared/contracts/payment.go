// Package contracts defines the versioned integration events exchanged through Kafka.
package contracts

import (
	"errors"

	"hse-market/internal/shared/domain"
)

const (
	PaymentRequestedTopic = "orders.payment-requested.v1"
	PaymentCompletedTopic = "payments.payment-completed.v1"
)

type PaymentRequested struct {
	EventID domain.ID `json:"event_id"`
	OrderID domain.ID `json:"order_id"`
	UserID  domain.ID `json:"user_id"`
	Amount  int64     `json:"amount"`
}

func (event PaymentRequested) Validate() error {
	if event.EventID.IsZero() || event.OrderID.IsZero() || event.UserID.IsZero() {
		return domain.ErrInvalidID
	}
	_, err := domain.NewAmount(event.Amount)
	return err
}

type Outcome string

const (
	Paid              Outcome = "PAID"
	AccountMissing    Outcome = "ACCOUNT_MISSING"
	InsufficientFunds Outcome = "INSUFFICIENT_FUNDS"
)

type PaymentCompleted struct {
	EventID domain.ID `json:"event_id"`
	OrderID domain.ID `json:"order_id"`
	UserID  domain.ID `json:"user_id"`
	Outcome Outcome   `json:"outcome"`
}

func (event PaymentCompleted) Validate() error {
	if event.EventID.IsZero() || event.OrderID.IsZero() || event.UserID.IsZero() {
		return domain.ErrInvalidID
	}
	switch event.Outcome {
	case Paid, AccountMissing, InsufficientFunds:
		return nil
	default:
		return errors.New("unknown payment outcome")
	}
}
