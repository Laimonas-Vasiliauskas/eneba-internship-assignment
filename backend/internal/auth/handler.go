package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"backend/internal/apiresponse"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type userRepository interface {
	Create(ctx context.Context, email, passwordHash string) (User, error)
	FindByEmail(ctx context.Context, email string) (User, error)
	FindByID(ctx context.Context, id int64) (User, error)
}

type Handler struct {
	repo      userRepository
	jwtSecret string
}

func NewHandler(repo userRepository, jwtSecret string) *Handler {
	return &Handler{repo: repo, jwtSecret: jwtSecret}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid registration input")
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid registration input")
		return
	}

	email, err := normalizeEmail(request.Email)
	if err != nil || !validPassword(request.Password) {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid email or password")
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(request.Password), bcrypt.DefaultCost)
	if err != nil {
		apiresponse.WriteError(w, http.StatusInternalServerError, "Registration failed")
		return
	}

	user, err := h.repo.Create(r.Context(), email, string(passwordHash))
	if isEmailConflict(err) {
		apiresponse.WriteError(w, http.StatusConflict, "Email already registered")
		return
	}
	if err != nil {
		apiresponse.WriteError(w, http.StatusInternalServerError, "Registration failed")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(user)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid login input")
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid login input")
		return
	}

	email, err := normalizeEmail(request.Email)
	if err != nil || !validPassword(request.Password) {
		apiresponse.WriteError(w, http.StatusBadRequest, "Invalid email or password")
		return
	}

	user, err := h.repo.FindByEmail(r.Context(), email)
	if errors.Is(err, pgx.ErrNoRows) {
		apiresponse.WriteError(w, http.StatusUnauthorized, "Invalid email or password")
		return
	}
	if err != nil {
		apiresponse.WriteError(w, http.StatusInternalServerError, "Login failed")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(request.Password)); err != nil {
		apiresponse.WriteError(w, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(user.ID, 10),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	})
	accessToken, err := token.SignedString([]byte(h.jwtSecret))
	if err != nil {
		apiresponse.WriteError(w, http.StatusInternalServerError, "Login failed")
		return
	}

	response := struct {
		ID          int64  `json:"id"`
		Email       string `json:"email"`
		AccessToken string `json:"access_token"`
	}{ID: user.ID, Email: user.Email, AccessToken: accessToken}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(response)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok || userID <= 0 {
		apiresponse.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	user, err := h.repo.FindByID(r.Context(), userID)
	if errors.Is(err, pgx.ErrNoRows) {
		apiresponse.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if err != nil {
		apiresponse.WriteError(w, http.StatusInternalServerError, "Request failed")
		return
	}

	response := struct {
		ID    int64  `json:"id"`
		Email string `json:"email"`
	}{ID: user.ID, Email: user.Email}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(response)
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > 254 {
		return "", errors.New("invalid email")
	}

	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "", errors.New("invalid email")
	}

	return email, nil
}

func validPassword(password string) bool {
	length := utf8.RuneCountInString(password)
	return utf8.ValidString(password) && length >= 8 && len([]byte(password)) <= 72
}

func isEmailConflict(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) &&
		postgresError.Code == "23505" &&
		postgresError.ConstraintName == "users_email_key"
}
