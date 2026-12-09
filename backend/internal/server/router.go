package server

import (
	"net/http"
	"net/http/httptest"

	"backend/internal/apiresponse"
	"backend/internal/auth"
	"backend/internal/checkout"
	"backend/internal/homepage"
	"backend/internal/orders"
	"backend/internal/products"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewRouter(database *pgxpool.Pool, jwtSecret, corsAllowedOrigin string) http.Handler {
	mux := http.NewServeMux()

	authRepo := auth.NewRepository(database)
	authHandler := auth.NewHandler(authRepo, jwtSecret)
	checkoutRepo := checkout.NewRepository(database)
	checkoutHandler := checkout.NewHandler(checkoutRepo)
	ordersRepo := orders.NewRepository(database)
	ordersHandler := orders.NewHandler(ordersRepo)
	productRepo := products.NewRepository(database)
	productHandler := products.NewHandler(productRepo)
	homepageRepo := homepage.NewRepository(database)
	homepageHandler := homepage.NewHandler(homepageRepo)
	authRateLimiter := newIPRateLimiter(authRequestsPerMinute, authRateLimitWindow)

	mux.HandleFunc("GET /api/products", productHandler.GetAll)
	mux.HandleFunc("GET /api/products/{id}", productHandler.GetByID)
	mux.HandleFunc("GET /api/products/{id}/offers", productHandler.GetOffers)
	mux.Handle("POST /api/auth/register", authRateLimiter.middleware(http.HandlerFunc(authHandler.Register)))
	mux.Handle("POST /api/auth/login", authRateLimiter.middleware(http.HandlerFunc(authHandler.Login)))
	mux.Handle("GET /api/auth/me", auth.AuthMiddleware(jwtSecret)(http.HandlerFunc(authHandler.Me)))
	mux.Handle("POST /api/checkout", auth.AuthMiddleware(jwtSecret)(http.HandlerFunc(checkoutHandler.Create)))
	mux.Handle("GET /api/orders", auth.AuthMiddleware(jwtSecret)(http.HandlerFunc(ordersHandler.List)))

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	mux.HandleFunc("GET /api/homepage/banner", homepageHandler.GetBanner)
	mux.HandleFunc("GET /api/homepage/best-sellers", homepageHandler.GetBestSellers)
	mux.HandleFunc("GET /api/homepage/deals", homepageHandler.GetDeals)

	return corsMiddleware(corsAllowedOrigin)(jsonErrorMiddleware(mux))
}

func jsonErrorMiddleware(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}

		response := httptest.NewRecorder()
		mux.ServeHTTP(response, r)
		if response.Code != http.StatusNotFound && response.Code != http.StatusMethodNotAllowed {
			for key, values := range response.Header() {
				w.Header()[key] = append([]string(nil), values...)
			}
			w.WriteHeader(response.Code)
			_, _ = w.Write(response.Body.Bytes())
			return
		}

		for key, values := range response.Header() {
			w.Header()[key] = append([]string(nil), values...)
		}
		apiresponse.WriteError(w, response.Code, http.StatusText(response.Code))
	})
}
