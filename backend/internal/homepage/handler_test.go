package homepage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGetBestSellersReturnsInternalServerErrorWhenDatabaseUnavailable(t *testing.T) {
	database, err := pgxpool.New(
		context.Background(),
		"postgres://test:test@127.0.0.1:1/test?sslmode=disable&connect_timeout=1",
	)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}
	defer database.Close()

	requestContext, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request := httptest.NewRequest(http.MethodGet, "/api/homepage/best-sellers", nil)
	request = request.WithContext(requestContext)
	recorder := httptest.NewRecorder()

	NewHandler(NewRepository(database)).GetBestSellers(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected application/json, got %q", got)
	}
	if got := strings.TrimSpace(recorder.Body.String()); got != `{"error":"Failed to get best sellers"}` {
		t.Fatalf("unexpected homepage error response %q", got)
	}
}

func TestGetDealsReturnsInternalServerErrorWhenDatabaseUnavailable(t *testing.T) {
	database, err := pgxpool.New(
		context.Background(),
		"postgres://test:test@127.0.0.1:1/test?sslmode=disable&connect_timeout=1",
	)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}
	defer database.Close()

	requestContext, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request := httptest.NewRequest(http.MethodGet, "/api/homepage/deals", nil)
	request = request.WithContext(requestContext)
	recorder := httptest.NewRecorder()

	NewHandler(NewRepository(database)).GetDeals(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected application/json, got %q", got)
	}
	if got := strings.TrimSpace(recorder.Body.String()); got != `{"error":"Failed to get deals"}` {
		t.Fatalf("unexpected homepage error response %q", got)
	}
}
