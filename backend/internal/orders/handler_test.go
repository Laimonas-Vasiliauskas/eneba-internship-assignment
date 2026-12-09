package orders

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"backend/internal/auth"
	"github.com/golang-jwt/jwt/v5"
)

const ordersTestSecret = "orders-handler-test-secret-32-bytes"

type fakeOrdersRepository struct {
	userID int64
	orders []Order
	err    error
	calls  int
}

func (r *fakeOrdersRepository) ListByUser(_ context.Context, userID int64) ([]Order, error) {
	r.calls++
	r.userID = userID
	return r.orders, r.err
}

func TestListRequiresAuthentication(t *testing.T) {
	repository := &fakeOrdersRepository{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/orders", nil)

	NewHandler(repository).List(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
	assertOrdersJSONError(t, recorder, "Unauthorized")
	if repository.calls != 0 {
		t.Fatal("repository was called without an authenticated user")
	}
}

func TestListReturnsAuthenticatedUsersOrders(t *testing.T) {
	createdAt := time.Date(2026, time.December, 9, 17, 0, 0, 0, time.UTC)
	repository := &fakeOrdersRepository{orders: []Order{{
		ID:              17,
		Status:          "paid",
		TotalPriceMinor: 2400,
		Currency:        "EUR",
		CreatedAt:       createdAt,
		Items: []Item{{
			ProductID:      5,
			ProductName:    "Test Game",
			SellerName:     "Test Seller",
			Quantity:       2,
			UnitPriceMinor: 1200,
			Keys:           []string{"test-key-a", "test-key-b"},
		}},
	}}}
	handler := authenticatedOrdersHandler(t, 42, NewHandler(repository).List)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/orders", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected application/json, got %q", recorder.Header().Get("Content-Type"))
	}
	if repository.calls != 1 || repository.userID != 42 {
		t.Fatalf("repository did not receive authenticated user ID: calls=%d user=%d", repository.calls, repository.userID)
	}
	var response []Order
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response) != 1 || response[0].ID != 17 || response[0].Status != "paid" || response[0].TotalPriceMinor != 2400 || response[0].Currency != "EUR" {
		t.Fatalf("unexpected order response: %+v", response)
	}
	if !response[0].CreatedAt.Equal(createdAt) || len(response[0].Items) != 1 {
		t.Fatalf("unexpected order date or items: %+v", response[0])
	}
	item := response[0].Items[0]
	if item.ProductID != 5 || item.ProductName != "Test Game" || item.SellerName != "Test Seller" || item.Quantity != 2 || item.UnitPriceMinor != 1200 || len(item.Keys) != 2 {
		t.Fatalf("unexpected order item: %+v", item)
	}
}

func TestListReturnsEmptyArrayAndHidesRepositoryErrors(t *testing.T) {
	t.Run("empty orders", func(t *testing.T) {
		handler := authenticatedOrdersHandler(t, 42, NewHandler(&fakeOrdersRepository{}).List)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/orders", nil))

		if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != "[]" {
			t.Fatalf("expected an empty JSON array, got status %d body %q", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("database error", func(t *testing.T) {
		handler := authenticatedOrdersHandler(t, 42, NewHandler(&fakeOrdersRepository{err: errors.New("private database details")}).List)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/orders", nil))

		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, recorder.Code)
		}
		assertOrdersJSONError(t, recorder, "Failed to fetch orders")
		if strings.Contains(recorder.Body.String(), "private database details") {
			t.Fatal("response exposed an internal error")
		}
	})
}

func assertOrdersJSONError(t *testing.T, recorder *httptest.ResponseRecorder, message string) {
	t.Helper()
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected application/json, got %q", got)
	}
	var response map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if len(response) != 1 || response["error"] != message {
		t.Fatalf("expected error %q, got %q", message, recorder.Body.String())
	}
}

func authenticatedOrdersHandler(t *testing.T, userID int64, handler http.HandlerFunc) http.Handler {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(ordersTestSecret))
	if err != nil {
		t.Fatalf("sign test token: %v", err)
	}
	authenticated := auth.AuthMiddleware(ordersTestSecret)(handler)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		authenticated.ServeHTTP(w, r)
	})
}
