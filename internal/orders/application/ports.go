package application

import (
	"context"
	"errors"

	"hse-market/internal/orders/domain"
	"hse-market/internal/shared/contracts"
	shared "hse-market/internal/shared/domain"
)

var ErrOrderNotFound = errors.New("order not found")

// Ordering and PaymentResults are the primary ports.
type Ordering interface {
	Create(context.Context, shared.ID, int64, string) (domain.OrderState, error)
	List(context.Context, shared.ID) ([]domain.OrderState, error)
	Get(context.Context, shared.ID, shared.ID) (domain.OrderState, error)
}

type PaymentResults interface {
	ApplyPaymentResult(context.Context, contracts.PaymentCompleted) error
}

// Store and OrderTransaction are secondary ports.
type Store interface {
	List(context.Context, shared.ID) ([]domain.OrderState, error)
	Get(context.Context, shared.ID, shared.ID) (domain.OrderState, error)
	InTransaction(context.Context, func(OrderTransaction) error) error
}

type OrderTransaction interface {
	InsertOrder(context.Context, domain.OrderState) error
	EnqueuePayment(context.Context, contracts.PaymentRequested) error
	LockOrder(context.Context, shared.ID, shared.ID) (domain.Order, error)
	SaveStatus(context.Context, domain.OrderState) error
}
