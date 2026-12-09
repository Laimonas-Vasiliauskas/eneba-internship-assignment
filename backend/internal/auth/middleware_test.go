package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestAuthMiddlewareStoresUserIDInRequestContext(t *testing.T) {
	token := signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{
		Subject:   "42",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	})
	var gotUserID int64
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ok bool
		gotUserID, ok = UserIDFromContext(r.Context())
		if !ok {
			http.Error(w, "missing user ID", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()

	AuthMiddleware(jwtTestKey)(next).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, recorder.Code)
	}
	if gotUserID != 42 {
		t.Fatalf("expected user ID 42, got %d", gotUserID)
	}
	if _, ok := UserIDFromContext(request.Context()); ok {
		t.Fatal("middleware modified the original request context")
	}
}

func TestAuthMiddlewareRejectsInvalidTokens(t *testing.T) {
	validToken := signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{
		Subject:   "42",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	})
	tests := []struct {
		name          string
		authorization string
	}{
		{name: "missing header"},
		{name: "wrong scheme", authorization: "Basic " + validToken},
		{name: "missing token", authorization: "Bearer"},
		{name: "extra authorization value", authorization: "Bearer " + validToken + " extra"},
		{name: "malformed token", authorization: "Bearer not-a-jwt"},
		{
			name:          "wrong signature",
			authorization: "Bearer " + signedTestToken(t, jwt.SigningMethodHS256, strings.Repeat("y", 32), jwt.RegisteredClaims{Subject: "42", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}),
		},
		{
			name:          "wrong signing method",
			authorization: "Bearer " + signedTestToken(t, jwt.SigningMethodHS384, jwtTestKey, jwt.RegisteredClaims{Subject: "42", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}),
		},
		{
			name:          "missing expiration",
			authorization: "Bearer " + signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{Subject: "42"}),
		},
		{
			name:          "expired token",
			authorization: "Bearer " + signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{Subject: "42", ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute))}),
		},
		{
			name:          "missing subject",
			authorization: "Bearer " + signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}),
		},
		{
			name:          "non-numeric subject",
			authorization: "Bearer " + signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{Subject: "user-42", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}),
		},
		{
			name:          "non-positive subject",
			authorization: "Bearer " + signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{Subject: "0", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				called = true
			})
			request := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if test.authorization != "" {
				request.Header.Set("Authorization", test.authorization)
			}
			recorder := httptest.NewRecorder()

			AuthMiddleware(jwtTestKey)(next).ServeHTTP(recorder, request)

			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
			}
			assertAuthError(t, recorder, "Unauthorized")
			if called {
				t.Fatal("next handler was called for an invalid token")
			}
		})
	}
}

func assertAuthError(t *testing.T, recorder *httptest.ResponseRecorder, message string) {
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

func TestUserIDFromContextReturnsFalseWhenNotSet(t *testing.T) {
	if _, ok := UserIDFromContext(httptest.NewRequest(http.MethodGet, "/", nil).Context()); ok {
		t.Fatal("expected no user ID in an unmodified context")
	}
}

func TestAuthMiddlewareAcceptsCaseInsensitiveBearerScheme(t *testing.T) {
	token := signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{
		Subject:   "7",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	})
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "bEaReR "+token)
	recorder := httptest.NewRecorder()

	AuthMiddleware(jwtTestKey)(next).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent || !called {
		t.Fatalf("expected case-insensitive Bearer scheme to be accepted, got status %d", recorder.Code)
	}
}

func signedTestToken(t *testing.T, method jwt.SigningMethod, key string, claims jwt.RegisteredClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, claims).SignedString([]byte(key))
	if err != nil {
		t.Fatal("could not create test JWT")
	}
	return token
}
