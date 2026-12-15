package httpapi

import (
	"errors"
	"net/http"

	"hse-market/internal/payments/application"
	"hse-market/internal/payments/domain"
	httpadapter "hse-market/internal/shared/adapters/primary/httpapi"
	shared "hse-market/internal/shared/domain"
)

type handlers struct {
	accounts application.Accounts
}

func New(accounts application.Accounts) http.Handler {
	h := handlers{accounts: accounts}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", httpadapter.Health)
	mux.HandleFunc("POST /api/accounts", h.create)
	mux.HandleFunc("POST /api/accounts/top-up", h.topUp)
	mux.HandleFunc("GET /api/accounts/balance", h.balance)
	return mux
}

type accountResponse struct {
	ID      shared.ID `json:"id"`
	UserID  shared.ID `json:"user_id"`
	Balance int64     `json:"balance"`
}

func sendAccount(w http.ResponseWriter, r *http.Request, status int, state domain.AccountState, err error) {
	switch {
	case errors.Is(err, application.ErrAccountNotFound):
		httpadapter.Problem(w, http.StatusNotFound, err.Error())
	case errors.Is(err, application.ErrAccountExists), errors.Is(err, domain.ErrBalanceOverflow):
		httpadapter.Problem(w, http.StatusConflict, err.Error())
	case errors.Is(err, shared.ErrInvalidAmount):
		httpadapter.Problem(w, http.StatusBadRequest, err.Error())
	case err != nil:
		httpadapter.InternalError(w, r, err)
	default:
		httpadapter.JSON(w, status, accountResponse{ID: state.ID, UserID: state.UserID, Balance: state.Balance})
	}
}

func (h handlers) create(w http.ResponseWriter, r *http.Request) {
	user, ok := httpadapter.UserID(w, r)
	if !ok {
		return
	}
	state, err := h.accounts.CreateAccount(r.Context(), user)
	sendAccount(w, r, http.StatusCreated, state, err)
}

func (h handlers) balance(w http.ResponseWriter, r *http.Request) {
	user, ok := httpadapter.UserID(w, r)
	if !ok {
		return
	}
	state, err := h.accounts.Balance(r.Context(), user)
	sendAccount(w, r, http.StatusOK, state, err)
}

func (h handlers) topUp(w http.ResponseWriter, r *http.Request) {
	user, ok := httpadapter.UserID(w, r)
	if !ok {
		return
	}
	var body struct {
		Amount int64 `json:"amount"`
	}
	if !httpadapter.Decode(w, r, &body) {
		return
	}
	state, err := h.accounts.TopUp(r.Context(), user, body.Amount)
	sendAccount(w, r, http.StatusOK, state, err)
}
