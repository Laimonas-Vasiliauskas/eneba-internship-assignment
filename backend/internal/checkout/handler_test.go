package checkout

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

const checkoutTestSecret = "checkout-handler-test-secret-32-bytes"
const checkoutTestIdempotencyKey = "2cb1dbb2-0fc7-4e31-bb3d-000000000001"

type fakeCheckoutRepository struct {
	userID         int64
	idempotencyKey string
	items          []ItemRequest
	order          Order
	replayed       bool
	err            error
	calls          int
}

func (r *fakeCheckoutRepository) Checkout(_ context.Context, userID int64, idempotencyKey string, items []ItemRequest) (Order, bool, error) {
	r.calls++
	r.userID = userID
	r.idempotencyKey = idempotencyKey
	r.items = items
	return r.order, r.replayed, r.err
}

func TestCreateRequiresAuthentication(t *testing.T) {
	repository := &fakeCheckoutRepository{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(`{"items":[{"offer_id":1,"quantity":1}]}`))

	NewHandler(repository).Create(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
	assertCheckoutJSONError(t, recorder, "Unauthorized")
	if repository.calls != 0 {
		t.Fatal("repository was called without an authenticated user")
	}
}

func TestCreateValidatesRequestBeforeCheckout(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantError string
	}{
		{name: "malformed JSON", body: `{`, wantError: "Invalid checkout input"},
		{name: "empty items", body: `{"items":[]}`, wantError: "At least one offer is required"},
		{name: "zero offer ID", body: `{"items":[{"offer_id":0,"quantity":1}]}`, wantError: "Offer IDs and quantities are outside the allowed limits"},
		{name: "negative quantity", body: `{"items":[{"offer_id":1,"quantity":-1}]}`, wantError: "Offer IDs and quantities are outside the allowed limits"},
		{name: "quantity exceeds limit", body: `{"items":[{"offer_id":1,"quantity":11}]}`, wantError: "Offer IDs and quantities are outside the allowed limits"},
		{name: "maximum int32 quantity", body: `{"items":[{"offer_id":1,"quantity":2147483647}]}`, wantError: "Offer IDs and quantities are outside the allowed limits"},
		{name: "duplicate offer", body: `{"items":[{"offer_id":1,"quantity":1},{"offer_id":1,"quantity":2}]}`, wantError: "Each offer may appear only once"},
		{name: "unknown field", body: `{"items":[{"offer_id":1,"quantity":1,"price":1}]}`, wantError: "Invalid checkout input"},
		{name: "trailing JSON", body: `{"items":[{"offer_id":1,"quantity":1}]} {}`, wantError: "Invalid checkout input"},
		{name: "too many distinct offers", body: checkoutBodyWithItems(21), wantError: "Checkout may contain at most 20 offers"},
		{name: "request body exceeds limit", body: `{"items":[{"offer_id":1,"quantity":1}]}` + strings.Repeat(" ", 16<<10), wantError: "Invalid checkout input"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeCheckoutRepository{}
			handler := authenticatedCheckoutHandler(t, 42, NewHandler(repository).Create)
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(test.body))
			request.Header.Set("Idempotency-Key", checkoutTestIdempotencyKey)

			handler.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
			}
			assertCheckoutJSONError(t, recorder, test.wantError)
			if repository.calls != 0 {
				t.Fatal("repository was called for invalid input")
			}
		})
	}
}

func TestCreateAcceptsCheckoutLimits(t *testing.T) {
	items := make([]ItemRequest, 20)
	for i := range items {
		items[i] = ItemRequest{OfferID: int64(i + 1), Quantity: 10}
	}
	body, err := json.Marshal(struct {
		Items []ItemRequest `json:"items"`
	}{Items: items})
	if err != nil {
		t.Fatalf("marshal checkout input: %v", err)
	}
	body = append(body, []byte(strings.Repeat(" ", maxCheckoutRequestBodyBytes-len(body)))...)
	repository := &fakeCheckoutRepository{}
	handler := authenticatedCheckoutHandler(t, 42, NewHandler(repository).Create)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(string(body)))
	request.Header.Set("Idempotency-Key", checkoutTestIdempotencyKey)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, recorder.Code, recorder.Body.String())
	}
	if repository.calls != 1 || len(repository.items) != 20 {
		t.Fatalf("expected one repository call with 20 offers, got calls=%d items=%d", repository.calls, len(repository.items))
	}
}

func checkoutBodyWithItems(count int) string {
	body, err := json.Marshal(struct {
		Items []ItemRequest `json:"items"`
	}{Items: makeCheckoutItems(count)})
	if err != nil {
		panic(err)
	}
	return string(body)
}

func makeCheckoutItems(count int) []ItemRequest {
	items := make([]ItemRequest, count)
	for i := range items {
		items[i] = ItemRequest{OfferID: int64(i + 1), Quantity: 1}
	}
	return items
}

func TestRepositoryRejectsCheckoutLimitsBeforeDatabaseAccess(t *testing.T) {
	tests := []struct {
		name  string
		items []ItemRequest
	}{
		{name: "quantity exceeds limit", items: []ItemRequest{{OfferID: 1, Quantity: maxQuantityPerOffer + 1}}},
		{name: "maximum int32 quantity", items: []ItemRequest{{OfferID: 1, Quantity: int32(1<<31 - 1)}}},
		{name: "too many offers", items: makeCheckoutItems(maxDistinctOffersPerCheckout + 1)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := NewRepository(nil).Checkout(context.Background(), 42, checkoutTestIdempotencyKey, test.items)
			if !errors.Is(err, ErrInvalidItems) {
				t.Fatalf("expected %v, got %v", ErrInvalidItems, err)
			}
		})
	}
}

func TestCreateReturnsOrderAndUsesAuthenticatedUser(t *testing.T) {
	repository := &fakeCheckoutRepository{order: Order{
		ID:              17,
		TotalPriceMinor: 2400,
		Currency:        "EUR",
		Items: []PurchasedItem{{
			OfferID:        9,
			Quantity:       2,
			UnitPriceMinor: 1200,
			Keys:           []string{"test-key-a", "test-key-b"},
		}},
	}}
	handler := authenticatedCheckoutHandler(t, 42, NewHandler(repository).Create)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(`{"items":[{"offer_id":9,"quantity":2}]}`))
	request.Header.Set("Idempotency-Key", checkoutTestIdempotencyKey)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected application/json, got %q", recorder.Header().Get("Content-Type"))
	}
	if repository.calls != 1 || repository.userID != 42 || repository.idempotencyKey != checkoutTestIdempotencyKey || len(repository.items) != 1 {
		t.Fatalf("unexpected repository call: calls=%d user=%d key=%q items=%v", repository.calls, repository.userID, repository.idempotencyKey, repository.items)
	}
	var response Order
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.ID != 17 || response.TotalPriceMinor != 2400 || response.Currency != "EUR" || len(response.Items) != 1 || len(response.Items[0].Keys) != 2 {
		t.Fatalf("unexpected checkout response: %+v", response)
	}
}

func TestCreateMapsCheckoutErrorsWithoutExposingDetails(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantError  string
	}{
		{name: "missing offer", err: ErrOfferNotFound, wantStatus: http.StatusBadRequest, wantError: "Offer not found"},
		{name: "non EUR offer", err: ErrOfferNotEUR, wantStatus: http.StatusConflict, wantError: "Offer is unavailable"},
		{name: "insufficient stock", err: ErrInsufficientStock, wantStatus: http.StatusConflict, wantError: "Offer is unavailable"},
		{name: "idempotency key reused", err: ErrIdempotencyKeyReuse, wantStatus: http.StatusConflict, wantError: "Idempotency key was already used with different checkout contents"},
		{name: "database failure", err: errors.New("private database details"), wantStatus: http.StatusInternalServerError, wantError: "Checkout failed"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := authenticatedCheckoutHandler(t, 42, NewHandler(&fakeCheckoutRepository{err: test.err}).Create)
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(`{"items":[{"offer_id":1,"quantity":1}]}`))
			request.Header.Set("Idempotency-Key", checkoutTestIdempotencyKey)

			handler.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("expected status %d, got %d", test.wantStatus, recorder.Code)
			}
			assertCheckoutJSONError(t, recorder, test.wantError)
			if strings.Contains(recorder.Body.String(), "private database details") {
				t.Fatal("response exposed an internal error")
			}
		})
	}
}

func TestCreateRequiresValidIdempotencyKey(t *testing.T) {
	tests := []struct {
		name string
		key  string
	}{
		{name: "missing"},
		{name: "malformed", key: "not-a-uuid"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeCheckoutRepository{}
			handler := authenticatedCheckoutHandler(t, 42, NewHandler(repository).Create)
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(`{"items":[{"offer_id":1,"quantity":1}]}`))
			if test.key != "" {
				request.Header.Set("Idempotency-Key", test.key)
			}

			handler.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
			}
			assertCheckoutJSONError(t, recorder, "A valid Idempotency-Key UUID is required")
			if repository.calls != 0 {
				t.Fatal("repository was called with an invalid idempotency key")
			}
		})
	}
}

func TestCreateNormalizesIdempotencyKey(t *testing.T) {
	repository := &fakeCheckoutRepository{}
	handler := authenticatedCheckoutHandler(t, 42, NewHandler(repository).Create)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(`{"items":[{"offer_id":9,"quantity":1}]}`))
	request.Header.Set("Idempotency-Key", strings.ToUpper(checkoutTestIdempotencyKey))

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, recorder.Code)
	}
	if repository.idempotencyKey != checkoutTestIdempotencyKey {
		t.Fatalf("expected normalized key %q, got %q", checkoutTestIdempotencyKey, repository.idempotencyKey)
	}
}

func TestCreateReturnsOKForIdempotentReplay(t *testing.T) {
	repository := &fakeCheckoutRepository{replayed: true, order: Order{ID: 17, Currency: "EUR"}}
	handler := authenticatedCheckoutHandler(t, 42, NewHandler(repository).Create)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(`{"items":[{"offer_id":9,"quantity":1}]}`))
	request.Header.Set("Idempotency-Key", checkoutTestIdempotencyKey)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected replay status %d, got %d", http.StatusOK, recorder.Code)
	}
}

func assertCheckoutJSONError(t *testing.T, recorder *httptest.ResponseRecorder, message string) {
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

func authenticatedCheckoutHandler(t *testing.T, userID int64, handler http.HandlerFunc) http.Handler {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(checkoutTestSecret))
	if err != nil {
		t.Fatalf("sign test token: %v", err)
	}
	authenticated := auth.AuthMiddleware(checkoutTestSecret)(handler)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		authenticated.ServeHTTP(w, r)
	})
}
