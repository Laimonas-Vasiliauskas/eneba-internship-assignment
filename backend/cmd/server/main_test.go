package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"backend/internal/server"
)

func newTestRouter() http.Handler {
	return server.NewRouter(nil, strings.Repeat("x", 32), "http://localhost:5173")
}

func TestHealthEndpoint(t *testing.T) {
	handler := newTestRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", contentType)
	}
	if body := recorder.Body.String(); body != `{"status":"ok"}` {
		t.Fatalf("expected body %q, got %q", `{"status":"ok"}`, body)
	}
}

func TestHealthEndpointRejectsOtherMethods(t *testing.T) {
	handler := newTestRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/health", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}

func TestRootEndpointIsNotRegistered(t *testing.T) {
	handler := newTestRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d", http.StatusNotFound, recorder.Code)
	}
}

func TestRouterDefaultErrorsUseJSON(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		path    string
		status  int
		message string
	}{
		{name: "not found", method: http.MethodGet, path: "/missing", status: http.StatusNotFound, message: "Not Found"},
		{name: "method not allowed", method: http.MethodPost, path: "/api/health", status: http.StatusMethodNotAllowed, message: "Method Not Allowed"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(test.method, test.path, nil)
			newTestRouter().ServeHTTP(recorder, request)

			if recorder.Code != test.status {
				t.Fatalf("expected status %d, got %d", test.status, recorder.Code)
			}
			assertJSONError(t, recorder, test.message)
			if test.status == http.StatusMethodNotAllowed && recorder.Header().Get("Allow") == "" {
				t.Fatal("expected the Allow header to be preserved")
			}
		})
	}
}

func assertJSONError(t *testing.T, recorder *httptest.ResponseRecorder, message string) {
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

func TestBestSellersEndpointRejectsOtherMethods(t *testing.T) {
	handler := newTestRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/homepage/best-sellers", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}

func TestDealsEndpointRejectsOtherMethods(t *testing.T) {
	handler := newTestRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/homepage/deals", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}

func TestRegisterEndpointRejectsOtherMethods(t *testing.T) {
	handler := newTestRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/auth/register", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}

func TestLoginEndpointIsRegisteredAndRejectsOtherMethods(t *testing.T) {
	handler := newTestRouter()

	postRecorder := httptest.NewRecorder()
	postRequest := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{}`))
	handler.ServeHTTP(postRecorder, postRequest)
	if postRecorder.Code != http.StatusBadRequest {
		t.Fatalf("expected registered POST endpoint to validate input with status %d, got %d", http.StatusBadRequest, postRecorder.Code)
	}

	getRecorder := httptest.NewRecorder()
	getRequest := httptest.NewRequest(http.MethodGet, "/api/auth/login", nil)
	handler.ServeHTTP(getRecorder, getRequest)
	if getRecorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, getRecorder.Code)
	}
}

func TestMeEndpointRequiresAuthentication(t *testing.T) {
	handler := newTestRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
}

func TestMeEndpointRejectsOtherMethods(t *testing.T) {
	handler := newTestRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/auth/me", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}

func TestCheckoutEndpointRequiresAuthenticationAndRejectsOtherMethods(t *testing.T) {
	handler := newTestRouter()
	postRecorder := httptest.NewRecorder()
	postRequest := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(`{"items":[{"offer_id":1,"quantity":1}]}`))
	handler.ServeHTTP(postRecorder, postRequest)
	if postRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected checkout to require authentication with status %d, got %d", http.StatusUnauthorized, postRecorder.Code)
	}

	getRecorder := httptest.NewRecorder()
	getRequest := httptest.NewRequest(http.MethodGet, "/api/checkout", nil)
	handler.ServeHTTP(getRecorder, getRequest)
	if getRecorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, getRecorder.Code)
	}
}

func TestOrdersEndpointRequiresAuthenticationAndRejectsOtherMethods(t *testing.T) {
	handler := newTestRouter()
	getRecorder := httptest.NewRecorder()
	getRequest := httptest.NewRequest(http.MethodGet, "/api/orders", nil)
	handler.ServeHTTP(getRecorder, getRequest)
	if getRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected orders to require authentication with status %d, got %d", http.StatusUnauthorized, getRecorder.Code)
	}

	postRecorder := httptest.NewRecorder()
	postRequest := httptest.NewRequest(http.MethodPost, "/api/orders", nil)
	handler.ServeHTTP(postRecorder, postRequest)
	if postRecorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, postRecorder.Code)
	}
}
