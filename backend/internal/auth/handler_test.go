package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

var jwtTestKey = strings.Repeat("x", 32)

type fakeUserRepository struct {
	email         string
	passwordHash  string
	user          User
	err           error
	findErr       error
	findEmail     string
	calls         int
	findCalls     int
	findByID      int64
	findByIDErr   error
	findByIDCalls int
}

func (r *fakeUserRepository) Create(_ context.Context, email, passwordHash string) (User, error) {
	r.calls++
	r.email = email
	r.passwordHash = passwordHash
	if r.err != nil {
		return User{}, r.err
	}
	return r.user, nil
}

func (r *fakeUserRepository) FindByEmail(_ context.Context, email string) (User, error) {
	r.findCalls++
	r.findEmail = email
	if r.findErr != nil {
		return User{}, r.findErr
	}
	return r.user, nil
}

func (r *fakeUserRepository) FindByID(_ context.Context, id int64) (User, error) {
	r.findByIDCalls++
	r.findByID = id
	if r.findByIDErr != nil {
		return User{}, r.findByIDErr
	}
	return r.user, nil
}

func TestRegisterNormalizesEmailHashesPasswordAndReturnsSafeUser(t *testing.T) {
	password := strings.Repeat("€", 24)
	repository := &fakeUserRepository{
		user: User{
			ID:           42,
			Email:        "alice@example.com",
			PasswordHash: "must-not-be-returned",
			CreatedAt:    time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
		},
	}
	handler := NewHandler(repository, jwtTestKey)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/register",
		strings.NewReader(fmt.Sprintf(`{"email":" Alice@Example.COM ","password":%q}`, password)),
	)
	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, recorder.Code)
	}
	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected application/json, got %q", recorder.Header().Get("Content-Type"))
	}
	if repository.calls != 1 || repository.email != "alice@example.com" {
		t.Fatalf("expected normalized email to be saved once, got calls=%d email=%q", repository.calls, repository.email)
	}
	if repository.passwordHash == password {
		t.Fatal("password was stored without hashing")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repository.passwordHash), []byte(password)); err != nil {
		t.Fatalf("saved hash does not match password: %v", err)
	}
	if body := recorder.Body.String(); strings.Contains(body, password) || strings.Contains(body, repository.passwordHash) || strings.Contains(body, repository.user.PasswordHash) {
		t.Fatal("response contains password material")
	}
	var response User
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.ID != 42 || response.Email != "alice@example.com" {
		t.Fatal("response contains unexpected user data")
	}
}

func TestRegisterValidatesInputBeforeSaving(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantError string
	}{
		{name: "malformed JSON", body: `{"email":`, wantError: "Invalid registration input"},
		{name: "trailing JSON", body: `{"email":"a@example.com","password":"12345678"} {}`, wantError: "Invalid registration input"},
		{name: "unknown field", body: `{"email":"a@example.com","password":"12345678","extra":true}`, wantError: "Invalid registration input"},
		{name: "invalid email", body: `{"email":"not-an-email","password":"12345678"}`, wantError: "Invalid email or password"},
		{name: "missing email", body: `{"password":"12345678"}`, wantError: "Invalid email or password"},
		{name: "password under eight characters", body: `{"email":"a@example.com","password":"1234567"}`, wantError: "Invalid email or password"},
		{name: "multibyte password under eight characters", body: `{"email":"a@example.com","password":"€€€€€€€"}`, wantError: "Invalid email or password"},
		{name: "password over bcrypt byte limit", body: fmt.Sprintf(`{"email":"a@example.com","password":%q}`, strings.Repeat("€", 25)), wantError: "Invalid email or password"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeUserRepository{}
			handler := NewHandler(repository, jwtTestKey)
			request := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(test.body))
			recorder := httptest.NewRecorder()

			handler.Register(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
			}
			assertAuthError(t, recorder, test.wantError)
			if repository.calls != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
}

func TestRegisterAcceptsEightCharacterPassword(t *testing.T) {
	repository := &fakeUserRepository{user: User{ID: 1, Email: "alice@example.com"}}
	handler := NewHandler(repository, jwtTestKey)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/register",
		strings.NewReader(`{"email":"alice@example.com","password":"12345678"}`),
	)
	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, recorder.Code)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repository.passwordHash), []byte("12345678")); err != nil {
		t.Fatalf("saved hash does not match password: %v", err)
	}
}

func TestRegisterReturnsConflictForExistingEmail(t *testing.T) {
	repository := &fakeUserRepository{err: &pgconn.PgError{
		Code:           "23505",
		ConstraintName: "users_email_key",
	}}
	handler := NewHandler(repository, jwtTestKey)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/register",
		strings.NewReader(`{"email":"alice@example.com","password":"12345678"}`),
	)
	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d", http.StatusConflict, recorder.Code)
	}
	assertAuthError(t, recorder, "Email already registered")
}

func TestRegisterDoesNotExposeRepositoryError(t *testing.T) {
	secret := "password-and-hash-must-not-leak"
	repository := &fakeUserRepository{err: fmt.Errorf("database failure: %s", secret)}
	handler := NewHandler(repository, jwtTestKey)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/register",
		strings.NewReader(`{"email":"alice@example.com","password":"12345678"}`),
	)
	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, recorder.Code)
	}
	assertAuthError(t, recorder, "Registration failed")
	if strings.Contains(recorder.Body.String(), secret) {
		t.Fatal("response exposed repository error details")
	}
}

func TestLoginNormalizesEmailVerifiesPasswordAndReturnsSafeUser(t *testing.T) {
	password := "correct-horse-battery"
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	repository := &fakeUserRepository{
		user: User{
			ID:           42,
			Email:        "alice@example.com",
			PasswordHash: string(passwordHash),
			CreatedAt:    time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
		},
	}
	handler := NewHandler(repository, jwtTestKey)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/login",
		strings.NewReader(fmt.Sprintf(`{"email":" Alice@Example.COM ","password":%q}`, password)),
	)
	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected application/json, got %q", recorder.Header().Get("Content-Type"))
	}
	if repository.findCalls != 1 || repository.findEmail != "alice@example.com" {
		t.Fatalf("expected normalized email lookup once, got calls=%d email=%q", repository.findCalls, repository.findEmail)
	}
	var response map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response) != 3 || string(response["id"]) != "42" || string(response["email"]) != `"alice@example.com"` {
		t.Fatal("unexpected login response fields")
	}
	var accessToken string
	if err := json.Unmarshal(response["access_token"], &accessToken); err != nil || accessToken == "" {
		t.Fatal("login response did not contain an access token")
	}
	keyFunc := func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(jwtTestKey), nil
	}
	var claims jwt.RegisteredClaims
	parsed, err := jwt.ParseWithClaims(accessToken, &claims, keyFunc)
	if err != nil || !parsed.Valid {
		t.Fatal("access token signature was invalid")
	}
	if claims.Subject != "42" {
		t.Fatalf("expected subject %q, got %q", "42", claims.Subject)
	}
	if claims.ExpiresAt == nil {
		t.Fatal("access token is missing its expiration")
	}
	remaining := time.Until(claims.ExpiresAt.Time)
	if remaining < time.Hour-time.Minute || remaining > time.Hour {
		t.Fatalf("expected expiration about one hour from now, got %s", remaining)
	}
	if _, err := jwt.ParseWithClaims(accessToken, &jwt.RegisteredClaims{}, func(*jwt.Token) (any, error) {
		return []byte(strings.Repeat("y", 32)), nil
	}); err == nil {
		t.Fatal("access token signature verified with a different key")
	}
	parser := jwt.NewParser(jwt.WithTimeFunc(func() time.Time {
		return claims.ExpiresAt.Time.Add(time.Second)
	}))
	expired, err := parser.ParseWithClaims(accessToken, &jwt.RegisteredClaims{}, keyFunc)
	if err == nil && expired.Valid {
		t.Fatal("access token remained valid after expiration")
	}
	if strings.Contains(recorder.Body.String(), password) || strings.Contains(recorder.Body.String(), string(passwordHash)) || strings.Contains(recorder.Body.String(), "password_hash") {
		t.Fatal("response contains password material")
	}
}

func TestLoginReturnsSameUnauthorizedResponseForUnknownEmailAndWrongPassword(t *testing.T) {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	tests := []struct {
		name    string
		user    User
		findErr error
	}{
		{name: "unknown email", findErr: pgx.ErrNoRows},
		{
			name: "wrong password",
			user: User{ID: 42, Email: "alice@example.com", PasswordHash: string(passwordHash)},
		},
	}

	var responseBody string
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeUserRepository{user: test.user, findErr: test.findErr}
			handler := NewHandler(repository, jwtTestKey)
			request := httptest.NewRequest(
				http.MethodPost,
				"/api/auth/login",
				strings.NewReader(`{"email":"alice@example.com","password":"wrong-password"}`),
			)
			recorder := httptest.NewRecorder()

			handler.Login(recorder, request)

			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
			}
			assertAuthError(t, recorder, "Invalid email or password")
			if test.name == "unknown email" {
				responseBody = recorder.Body.String()
			} else if recorder.Body.String() != responseBody {
				t.Fatalf("expected same unauthorized response %q, got %q", responseBody, recorder.Body.String())
			}
		})
	}
}

func TestLoginValidatesInputBeforeLookup(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantError string
	}{
		{name: "malformed JSON", body: `{"email":`, wantError: "Invalid login input"},
		{name: "trailing JSON", body: `{"email":"a@example.com","password":"12345678"} {}`, wantError: "Invalid login input"},
		{name: "unknown field", body: `{"email":"a@example.com","password":"12345678","extra":true}`, wantError: "Invalid login input"},
		{name: "invalid email", body: `{"email":"not-an-email","password":"12345678"}`, wantError: "Invalid email or password"},
		{name: "missing email", body: `{"password":"12345678"}`, wantError: "Invalid email or password"},
		{name: "missing password", body: `{"email":"a@example.com"}`, wantError: "Invalid email or password"},
		{name: "short password", body: `{"email":"a@example.com","password":"1234567"}`, wantError: "Invalid email or password"},
		{name: "password over bcrypt byte limit", body: fmt.Sprintf(`{"email":"a@example.com","password":%q}`, strings.Repeat("€", 25)), wantError: "Invalid email or password"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeUserRepository{}
			handler := NewHandler(repository, jwtTestKey)
			request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(test.body))
			recorder := httptest.NewRecorder()

			handler.Login(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
			}
			assertAuthError(t, recorder, test.wantError)
			if repository.findCalls != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
}

func TestLoginDoesNotExposeRepositoryError(t *testing.T) {
	secret := "password-and-hash-must-not-leak"
	repository := &fakeUserRepository{findErr: fmt.Errorf("database failure: %s", secret)}
	handler := NewHandler(repository, jwtTestKey)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/login",
		strings.NewReader(`{"email":"alice@example.com","password":"12345678"}`),
	)
	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, recorder.Code)
	}
	assertAuthError(t, recorder, "Login failed")
	if strings.Contains(recorder.Body.String(), secret) {
		t.Fatal("response exposed repository error details")
	}
}

func TestMeReturnsOnlyAuthenticatedUserIDAndEmail(t *testing.T) {
	repository := &fakeUserRepository{user: User{
		ID:           42,
		Email:        "alice@example.com",
		PasswordHash: "must-not-be-returned",
		CreatedAt:    time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
	}}
	handler := NewHandler(repository, jwtTestKey)
	token := signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{
		Subject:   "42",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	})
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()

	AuthMiddleware(jwtTestKey)(http.HandlerFunc(handler.Me)).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected application/json, got %q", recorder.Header().Get("Content-Type"))
	}
	if repository.findByIDCalls != 1 || repository.findByID != 42 {
		t.Fatalf("expected lookup by authenticated ID 42 once, got calls=%d id=%d", repository.findByIDCalls, repository.findByID)
	}
	var response map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response) != 2 || string(response["id"]) != "42" || string(response["email"]) != `"alice@example.com"` {
		t.Fatal("response did not contain exactly the authenticated user's ID and email")
	}
	if strings.Contains(recorder.Body.String(), repository.user.PasswordHash) || strings.Contains(recorder.Body.String(), "created_at") {
		t.Fatal("response contains fields other than ID and email")
	}
}

func TestMeReturnsUnauthorizedWhenUserIsMissing(t *testing.T) {
	repository := &fakeUserRepository{findByIDErr: pgx.ErrNoRows}
	handler := NewHandler(repository, jwtTestKey)
	token := signedTestToken(t, jwt.SigningMethodHS256, jwtTestKey, jwt.RegisteredClaims{
		Subject:   "42",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	})
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()

	AuthMiddleware(jwtTestKey)(http.HandlerFunc(handler.Me)).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
	assertAuthError(t, recorder, "Unauthorized")
	if repository.findByIDCalls != 1 || repository.findByID != 42 {
		t.Fatal("expected lookup by the authenticated user ID")
	}
}

func TestMeRejectsMissingContextUserID(t *testing.T) {
	repository := &fakeUserRepository{}
	handler := NewHandler(repository, jwtTestKey)
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	recorder := httptest.NewRecorder()

	handler.Me(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
	assertAuthError(t, recorder, "Unauthorized")
	if repository.findByIDCalls != 0 {
		t.Fatal("repository was called without an authenticated user ID")
	}
}

func TestMeDoesNotExposeRepositoryError(t *testing.T) {
	secret := "database-detail-must-not-leak"
	repository := &fakeUserRepository{findByIDErr: fmt.Errorf("database failure: %s", secret)}
	handler := NewHandler(repository, jwtTestKey)
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request = request.WithContext(context.WithValue(request.Context(), userIDContextKey{}, int64(42)))
	recorder := httptest.NewRecorder()

	handler.Me(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, recorder.Code)
	}
	assertAuthError(t, recorder, "Request failed")
	if strings.Contains(recorder.Body.String(), secret) {
		t.Fatal("response exposed repository error details")
	}
}
