package application

import (
	"context"
	"errors"

	"hse-market/internal/payments/domain"
	"hse-market/internal/shared/contracts"
	shared "hse-market/internal/shared/domain"
)

var (
	ErrAccountNotFound = errors.New("account not found")
	ErrAccountExists   = errors.New("account already exists")
)

// Accounts, PaymentRequests and PendingPayments are primary ports.
type Accounts interface {
	CreateAccount(context.Context, shared.ID) (domain.AccountState, error)
	TopUp(context.Context, shared.ID, int64) (domain.AccountState, error)
	Balance(context.Context, shared.ID) (domain.AccountState, error)
}

type PaymentRequests interface {
	AcceptPayment(context.Context, contracts.PaymentRequested) error
}

type PendingPayments interface {
	ProcessNextPayment(context.Context) (bool, error)
}

// Store and PaymentTransaction are secondary ports.
type Store interface {
	InsertAccount(context.Context, domain.AccountState) error
	GetAccount(context.Context, shared.ID) (domain.AccountState, error)
	SavePaymentRequest(context.Context, contracts.PaymentRequested) error
	InTransaction(context.Context, func(PaymentTransaction) error) error
}

type PaymentTransaction interface {
	LockAccount(context.Context, shared.ID) (domain.Account, error)
	SaveBalance(context.Context, domain.AccountState) error
	LockNextPayment(context.Context) (contracts.PaymentRequested, bool, error)
	MarkPaymentProcessed(context.Context, shared.ID) error
	EnqueueResult(context.Context, contracts.PaymentCompleted) error
}
