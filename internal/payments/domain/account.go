package domain

import (
	"errors"
	"math"

	shared "hse-market/internal/shared/domain"
)

var (
	ErrBalanceOverflow   = errors.New("top-up would overflow the account balance")
	ErrInsufficientFunds = errors.New("insufficient funds")
)

type Account struct {
	state AccountState
}

type AccountState struct {
	ID      shared.ID
	UserID  shared.ID
	Balance int64
}

func NewAccount(userID shared.ID) (Account, error) {
	if userID.IsZero() {
		return Account{}, shared.ErrInvalidID
	}
	return RestoreAccount(AccountState{ID: shared.NewID(), UserID: userID}), nil
}

func RestoreAccount(state AccountState) Account {
	return Account{state: state}
}

func (account Account) State() AccountState {
	return account.state
}

func (account *Account) Credit(amount shared.Amount) error {
	kopecks := amount.Kopecks()
	if kopecks <= 0 {
		return shared.ErrInvalidAmount
	}
	if kopecks > math.MaxInt64-account.state.Balance {
		return ErrBalanceOverflow
	}
	account.state.Balance += kopecks
	return nil
}

func (account *Account) Debit(amount shared.Amount) error {
	kopecks := amount.Kopecks()
	if kopecks <= 0 {
		return shared.ErrInvalidAmount
	}
	if kopecks > account.state.Balance {
		return ErrInsufficientFunds
	}
	account.state.Balance -= kopecks
	return nil
}
