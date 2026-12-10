package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testCORSOrigin = "http://localhost:5173"

func TestCORSAllowsConfiguredOrigin(t *testing.T) {
	called := false
	handler := corsMiddleware(testCORSOrigin)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", testCORSOrigin)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if !called {
		t.Fatal("expected the next handler to be called")
	}
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, recorder.Code)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != testCORSOrigin {
		t.Fatalf("expected allowed origin %q, got %q", testCORSOrigin, got)
	}
}

func TestCORSRejectsUnapprovedOrigin(t *testing.T) {
	called := false
	handler := corsMiddleware(testCORSOrigin)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://unapproved.example.com")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if called {
		t.Fatal("next handler must not be called for an unapproved origin")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected application/json, got %q", got)
	}
	if got := strings.TrimSpace(recorder.Body.String()); got != `{"error":"origin not allowed"}` {
		t.Fatalf("unexpected CORS error response %q", got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unapproved origin must not receive CORS permission, got %q", got)
	}
}

func TestCORSHandlesPreflight(t *testing.T) {
	called := false
	handler := corsMiddleware(testCORSOrigin)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	request := httptest.NewRequest(http.MethodOptions, "/api/auth/login", nil)
	request.Header.Set("Origin", testCORSOrigin)
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type, authorization, idempotency-key")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if called {
		t.Fatal("preflight must not reach the next handler")
	}
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, recorder.Code)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != testCORSOrigin {
		t.Errorf("expected allowed origin %q, got %q", testCORSOrigin, got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Methods"); got != "GET, POST, OPTIONS" {
		t.Errorf("unexpected allowed methods %q", got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type, Authorization, Idempotency-Key" {
		t.Errorf("unexpected allowed headers %q", got)
	}
}

func TestCORSRejectsUnsupportedPreflightRequirements(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		headers string
	}{
		{name: "method", method: http.MethodDelete},
		{name: "header", method: http.MethodGet, headers: "X-Not-Allowed"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodOptions, "/", nil)
			request.Header.Set("Origin", testCORSOrigin)
			request.Header.Set("Access-Control-Request-Method", test.method)
			request.Header.Set("Access-Control-Request-Headers", test.headers)
			recorder := httptest.NewRecorder()

			corsMiddleware(testCORSOrigin)(http.NotFoundHandler()).ServeHTTP(recorder, request)

			if recorder.Code != http.StatusForbidden {
				t.Fatalf("expected status %d, got %d", http.StatusForbidden, recorder.Code)
			}
			if got := strings.TrimSpace(recorder.Body.String()); got != `{"error":"preflight request not allowed"}` {
				t.Fatalf("unexpected preflight error response %q", got)
			}
		})
	}
}

func TestCORSAllowsRequestsWithoutOrigin(t *testing.T) {
	called := false
	handler := corsMiddleware(testCORSOrigin)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if !called || recorder.Code != http.StatusNoContent {
		t.Fatalf("request without Origin should pass through; called=%t status=%d", called, recorder.Code)
	}
}

func TestRouterAppliesCORSToRoutes(t *testing.T) {
	handler := NewRouter(nil, strings.Repeat("x", 32), testCORSOrigin)
	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	request.Header.Set("Origin", testCORSOrigin)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != testCORSOrigin {
		t.Fatalf("expected router CORS origin %q, got %q", testCORSOrigin, got)
	}
}

func TestCORSUsesExactConfiguredProductionOrigin(t *testing.T) {
	productionOrigin := "https://marketplace.example.vercel.app"
	handler := NewRouter(nil, strings.Repeat("x", 32), productionOrigin)

	allowedRequest := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	allowedRequest.Header.Set("Origin", productionOrigin)
	allowedRecorder := httptest.NewRecorder()
	handler.ServeHTTP(allowedRecorder, allowedRequest)
	if allowedRecorder.Code != http.StatusOK {
		t.Fatalf("expected production origin status %d, got %d", http.StatusOK, allowedRecorder.Code)
	}
	if got := allowedRecorder.Header().Get("Access-Control-Allow-Origin"); got != productionOrigin {
		t.Fatalf("expected production origin %q, got %q", productionOrigin, got)
	}

	for _, origin := range []string{"http://localhost:5173", "https://other.example.vercel.app"} {
		request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		request.Header.Set("Origin", origin)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusForbidden {
			t.Errorf("expected origin %q to be rejected with %d, got %d", origin, http.StatusForbidden, recorder.Code)
		}
	}
}
