package checkout

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"backend/internal/apiresponse"
	"backend/internal/auth"
)

type checkoutRepository interface {
	Checkout(ctx context.Context, userID int64, idempotencyKey string, items []ItemRequest) (Order, bool, error)
}

type Handler struct {
	repo checkoutRepository
}

func NewHandler(repo checkoutRepository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok || userID <= 0 {
		apiresponse.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	idempotencyKey := strings.ToLower(strings.TrimSpace(r.Header.Get("Idempotency-Key")))
	if !validIdempotencyKey(idempotencyKey) {
		apiresponse.WriteError(w, http.StatusBadRequest, "A valid Idempotency-Key UUID is required")
		return
	}

	var request struct {
		Items []ItemRequest `json:"items"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCheckoutRequestBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid checkout input")
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid checkout input")
		return
	}
	if len(request.Items) == 0 {
		apiresponse.WriteError(w, http.StatusBadRequest, "At least one offer is required")
		return
	}
	if len(request.Items) > maxDistinctOffersPerCheckout {
		apiresponse.WriteError(w, http.StatusBadRequest, "Checkout may contain at most 20 offers")
		return
	}
	seenOffers := make(map[int64]struct{}, len(request.Items))
	for _, item := range request.Items {
		if item.OfferID <= 0 || item.Quantity <= 0 || item.Quantity > maxQuantityPerOffer {
			apiresponse.WriteError(w, http.StatusBadRequest, "Offer IDs and quantities are outside the allowed limits")
			return
		}
		if _, exists := seenOffers[item.OfferID]; exists {
			apiresponse.WriteError(w, http.StatusBadRequest, "Each offer may appear only once")
			return
		}
		seenOffers[item.OfferID] = struct{}{}
	}

	order, replayed, err := h.repo.Checkout(r.Context(), userID, idempotencyKey, request.Items)
	if errors.Is(err, ErrInvalidItems) || errors.Is(err, ErrInvalidIdempotencyKey) || errors.Is(err, ErrPriceOverflow) {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid checkout input")
		return
	}
	if errors.Is(err, ErrIdempotencyKeyReuse) {
		apiresponse.WriteError(w, http.StatusConflict, "Idempotency key was already used with different checkout contents")
		return
	}
	if errors.Is(err, ErrOfferNotFound) {
		apiresponse.WriteError(w, http.StatusBadRequest, "Offer not found")
		return
	}
	if errors.Is(err, ErrOfferNotEUR) || errors.Is(err, ErrInsufficientStock) {
		apiresponse.WriteError(w, http.StatusConflict, "Offer is unavailable")
		return
	}
	if err != nil {
		apiresponse.WriteError(w, http.StatusInternalServerError, "Checkout failed")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if replayed {
		w.WriteHeader(http.StatusOK)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
	_ = json.NewEncoder(w).Encode(order)
}
