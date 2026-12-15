package httpapi

import (
	"errors"
	"net/http"
	"time"

	"hse-market/internal/orders/application"
	"hse-market/internal/orders/domain"
	httpadapter "hse-market/internal/shared/adapters/primary/httpapi"
	shared "hse-market/internal/shared/domain"
)

type handlers struct {
	orders application.Ordering
}

func New(orders application.Ordering) http.Handler {
	h := handlers{orders: orders}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", httpadapter.Health)
	mux.HandleFunc("POST /api/orders", h.create)
	mux.HandleFunc("GET /api/orders", h.list)
	mux.HandleFunc("GET /api/orders/{order_id}", h.get)
	return mux
}

type orderResponse struct {
	ID          shared.ID     `json:"id"`
	UserID      shared.ID     `json:"user_id"`
	Amount      int64         `json:"amount"`
	Description string        `json:"description"`
	Status      domain.Status `json:"status"`
	CreatedAt   time.Time     `json:"created_at"`
}

func response(state domain.OrderState) orderResponse {
	return orderResponse{
		ID: state.ID, UserID: state.UserID, Amount: state.Amount.Kopecks(),
		Description: state.Description, Status: state.Status, CreatedAt: state.CreatedAt,
	}
}

func (h handlers) create(w http.ResponseWriter, r *http.Request) {
	user, ok := httpadapter.UserID(w, r)
	if !ok {
		return
	}
	var body struct {
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
	}
	if !httpadapter.Decode(w, r, &body) {
		return
	}
	state, err := h.orders.Create(r.Context(), user, body.Amount, body.Description)
	switch {
	case errors.Is(err, shared.ErrInvalidAmount), errors.Is(err, domain.ErrInvalidDescription):
		httpadapter.Problem(w, http.StatusBadRequest, err.Error())
	case err != nil:
		httpadapter.InternalError(w, r, err)
	default:
		w.Header().Set("Location", "/api/orders/"+state.ID.String())
		httpadapter.JSON(w, http.StatusCreated, response(state))
	}
}

func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	user, ok := httpadapter.UserID(w, r)
	if !ok {
		return
	}
	states, err := h.orders.List(r.Context(), user)
	if err != nil {
		httpadapter.InternalError(w, r, err)
		return
	}
	orders := make([]orderResponse, 0, len(states))
	for _, state := range states {
		orders = append(orders, response(state))
	}
	httpadapter.JSON(w, http.StatusOK, orders)
}

func (h handlers) get(w http.ResponseWriter, r *http.Request) {
	user, ok := httpadapter.UserID(w, r)
	if !ok {
		return
	}
	id, err := shared.ParseID(r.PathValue("order_id"))
	if err != nil {
		httpadapter.Problem(w, http.StatusBadRequest, "order_id must be a non-nil UUID")
		return
	}
	state, err := h.orders.Get(r.Context(), user, id)
	switch {
	case errors.Is(err, application.ErrOrderNotFound):
		httpadapter.Problem(w, http.StatusNotFound, err.Error())
	case err != nil:
		httpadapter.InternalError(w, r, err)
	default:
		httpadapter.JSON(w, http.StatusOK, response(state))
	}
}
