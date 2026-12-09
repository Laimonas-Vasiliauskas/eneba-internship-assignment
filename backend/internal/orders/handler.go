package orders

import (
	"context"
	"encoding/json"
	"net/http"

	"backend/internal/apiresponse"
	"backend/internal/auth"
)

type ordersRepository interface {
	ListByUser(ctx context.Context, userID int64) ([]Order, error)
}

type Handler struct {
	repo ordersRepository
}

func NewHandler(repo ordersRepository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok || userID <= 0 {
		apiresponse.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	orders, err := h.repo.ListByUser(r.Context(), userID)
	if err != nil {
		apiresponse.WriteError(w, http.StatusInternalServerError, "Failed to fetch orders")
		return
	}
	if orders == nil {
		orders = []Order{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(orders)
}
