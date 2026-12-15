package application

import (
	"context"
	"errors"

	"hse-market/internal/payments/domain"
	"hse-market/internal/shared/contracts"
	shared "hse-market/internal/shared/domain"
)

type Service struct {
	store Store
}

func New(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) CreateAccount(ctx context.Context, userID shared.ID) (domain.AccountState, error) {
	account, err := domain.NewAccount(userID)
	if err != nil {
		return domain.AccountState{}, err
	}
	state := account.State()
	if err := s.store.InsertAccount(ctx, state); err != nil {
		return domain.AccountState{}, err
	}
	return state, nil
}

func (s *Service) TopUp(ctx context.Context, userID shared.ID, kopecks int64) (domain.AccountState, error) {
	amount, err := shared.NewAmount(kopecks)
	if err != nil {
		return domain.AccountState{}, err
	}
	var state domain.AccountState
	err = s.store.InTransaction(ctx, func(tx PaymentTransaction) error {
		account, err := tx.LockAccount(ctx, userID)
		if err != nil {
			return err
		}
		if err := account.Credit(amount); err != nil {
			return err
		}
		state = account.State()
		return tx.SaveBalance(ctx, state)
	})
	if err != nil {
		return domain.AccountState{}, err
	}
	return state, nil
}

func (s *Service) Balance(ctx context.Context, userID shared.ID) (domain.AccountState, error) {
	return s.store.GetAccount(ctx, userID)
}

func (s *Service) AcceptPayment(ctx context.Context, request contracts.PaymentRequested) error {
	if err := request.Validate(); err != nil {
		return err
	}
	return s.store.SavePaymentRequest(ctx, request)
}

func (s *Service) ProcessNextPayment(ctx context.Context) (bool, error) {
	var processed bool
	err := s.store.InTransaction(ctx, func(tx PaymentTransaction) error {
		request, found, err := tx.LockNextPayment(ctx)
		if err != nil || !found {
			return err
		}

		outcome, err := charge(ctx, tx, request)
		if err != nil {
			return err
		}
		result := contracts.PaymentCompleted{
			EventID: shared.NewID(), OrderID: request.OrderID, UserID: request.UserID, Outcome: outcome,
		}
		if err := tx.EnqueueResult(ctx, result); err != nil {
			return err
		}
		if err := tx.MarkPaymentProcessed(ctx, request.OrderID); err != nil {
			return err
		}
		processed = true
		return nil
	})
	return processed && err == nil, err
}

func charge(ctx context.Context, tx PaymentTransaction, request contracts.PaymentRequested) (contracts.Outcome, error) {
	amount, err := shared.NewAmount(request.Amount)
	if err != nil {
		return "", err
	}
	account, err := tx.LockAccount(ctx, request.UserID)
	if errors.Is(err, ErrAccountNotFound) {
		return contracts.AccountMissing, nil
	}
	if err != nil {
		return "", err
	}
	err = account.Debit(amount)
	if errors.Is(err, domain.ErrInsufficientFunds) {
		return contracts.InsufficientFunds, nil
	}
	if err != nil {
		return "", err
	}
	return contracts.Paid, tx.SaveBalance(ctx, account.State())
}
