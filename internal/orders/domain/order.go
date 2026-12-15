package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	shared "hse-market/internal/shared/domain"
)

var ErrInvalidDescription = errors.New("description must contain between 1 and 500 characters")

type Status string

const (
	New       Status = "NEW"
	Finished  Status = "FINISHED"
	Cancelled Status = "CANCELLED"
)

type Order struct {
	state OrderState
}

type OrderState struct {
	ID          shared.ID
	UserID      shared.ID
	Amount      shared.Amount
	Description string
	Status      Status
	CreatedAt   time.Time
}

func NewOrder(userID shared.ID, amount shared.Amount, description string, now time.Time) (Order, error) {
	description = strings.TrimSpace(description)
	if description == "" || utf8.RuneCountInString(description) > 500 || strings.ContainsRune(description, 0) {
		return Order{}, ErrInvalidDescription
	}
	if userID.IsZero() {
		return Order{}, shared.ErrInvalidID
	}
	if amount.Kopecks() <= 0 {
		return Order{}, shared.ErrInvalidAmount
	}
	return RestoreOrder(OrderState{
		ID: shared.NewID(), UserID: userID, Amount: amount,
		Description: description, Status: New, CreatedAt: now.UTC(),
	}), nil
}

func RestoreOrder(state OrderState) Order {
	return Order{state: state}
}

func (order Order) State() OrderState {
	return order.state
}

func (order *Order) CompletePayment(paid bool) bool {
	if order.state.Status != New {
		return false
	}
	order.state.Status = Cancelled
	if paid {
		order.state.Status = Finished
	}
	return true
}
