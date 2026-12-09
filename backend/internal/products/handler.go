package products

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"backend/internal/apiresponse"
	"github.com/jackc/pgx/v5"
)

type Handler struct {
	repo *Repository
}

func NewHandler(repo *Repository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) GetAll(w http.ResponseWriter, r *http.Request) {
	platform := r.URL.Query().Get("platform")
	region := r.URL.Query().Get("region")
	sort := r.URL.Query().Get("sort")
	search := r.URL.Query().Get("search")

	minPrice, err := parsePrice(r.URL.Query().Get("min_price"))
	if err != nil {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid min_price")
		return
	}

	var maxPrice *int64
	if value := r.URL.Query().Get("max_price"); value != "" {
		parsedMaxPrice, err := parsePrice(value)
		if err != nil {
			apiresponse.WriteError(w, http.StatusBadRequest, "Invalid max_price")
			return
		}
		maxPrice = &parsedMaxPrice
	}

	if maxPrice != nil && minPrice > *maxPrice {
		apiresponse.WriteError(w, http.StatusBadRequest, "min_price cannot exceed max_price")
		return
	}

	products, err := h.repo.GetAll(
		r.Context(), platform, region, minPrice, maxPrice, sort, search,
	)

	if err != nil {
		log.Println(err)
		apiresponse.WriteError(w, http.StatusInternalServerError, "Failed to get products")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(products)
}

func parsePrice(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}

	price, err := strconv.ParseInt(value, 10, 64)
	if err != nil || price < 0 {
		return 0, errors.New("invalid price")
	}

	return price, nil
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid product ID")
		return
	}

	product, err := h.repo.GetByID(r.Context(), id)

	if errors.Is(err, pgx.ErrNoRows) {
		apiresponse.WriteError(w, http.StatusNotFound, "Product not found")
		return
	}

	if err != nil {
		log.Println(err)
		apiresponse.WriteError(w, http.StatusInternalServerError, "Failed to get product")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(product)
}

func (h *Handler) GetOffers(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid product ID")
		return
	}

	offers, err := h.repo.GetOffers(r.Context(), id)
	if err != nil {
		log.Println(err)
		apiresponse.WriteError(w, http.StatusInternalServerError, "Failed to get offers")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(offers)
}
