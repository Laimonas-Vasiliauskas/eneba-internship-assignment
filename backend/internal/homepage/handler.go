package homepage

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"backend/internal/apiresponse"
	"github.com/jackc/pgx/v5"
)

type Handler struct {
	repo *Repository
}

func NewHandler(repo *Repository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) GetBanner(w http.ResponseWriter, r *http.Request) {
	banner, err := h.repo.GetBanner(r.Context())

	if errors.Is(err, pgx.ErrNoRows) {
		apiresponse.WriteError(w, http.StatusNotFound, "Banner not found")
		return
	}

	if err != nil {
		log.Println(err)
		apiresponse.WriteError(w, http.StatusInternalServerError, "Failed to get banner")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(banner)
}

func (h *Handler) GetBestSellers(w http.ResponseWriter, r *http.Request) {
	products, err := h.repo.GetBestSellers(r.Context())
	if err != nil {
		log.Println(err)
		apiresponse.WriteError(w, http.StatusInternalServerError, "Failed to get best sellers")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(products)
}

func (h *Handler) GetDeals(w http.ResponseWriter, r *http.Request) {
	products, err := h.repo.GetDeals(r.Context())
	if err != nil {
		log.Println(err)
		apiresponse.WriteError(w, http.StatusInternalServerError, "Failed to get deals")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(products)
}
