package application

import (
	"context"
	"errors"
	"time"

	"hse-market/internal/orders/domain"
	"hse-market/internal/shared/contracts"
	shared "hse-market/internal/shared/domain"
)

type Service struct {
	store Store
}

func New(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Create(ctx context.Context, userID shared.ID, kopecks int64, description string) (domain.OrderState, error) {
	amount, err := shared.NewAmount(kopecks)
	if err != nil {
		return domain.OrderState{}, err
	}
	order, err := domain.NewOrder(userID, amount, description, time.Now())
	if err != nil {
		return domain.OrderState{}, err
	}

	state := order.State()
	request := contracts.PaymentRequested{
		EventID: shared.NewID(), OrderID: state.ID, UserID: state.UserID, Amount: state.Amount.Kopecks(),
	}
	err = s.store.InTransaction(ctx, func(tx OrderTransaction) error {
		if err := tx.InsertOrder(ctx, state); err != nil {
			return err
		}
		return tx.EnqueuePayment(ctx, request)
	})
	if err != nil {
		return domain.OrderState{}, err
	}
	return state, nil
}

func (s *Service) List(ctx context.Context, userID shared.ID) ([]domain.OrderState, error) {
	return s.store.List(ctx, userID)
}

func (s *Service) Get(ctx context.Context, userID, orderID shared.ID) (domain.OrderState, error) {
	return s.store.Get(ctx, userID, orderID)
}

func (s *Service) ApplyPaymentResult(ctx context.Context, result contracts.PaymentCompleted) error {
	if err := result.Validate(); err != nil {
		return err
	}
	return s.store.InTransaction(ctx, func(tx OrderTransaction) error {
		order, err := tx.LockOrder(ctx, result.UserID, result.OrderID)
		if errors.Is(err, ErrOrderNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !order.CompletePayment(result.Outcome == contracts.Paid) {
			return nil
		}
		return tx.SaveStatus(ctx, order.State())
	})
}
