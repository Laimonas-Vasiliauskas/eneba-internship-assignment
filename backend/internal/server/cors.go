package server

import (
	"net/http"
	"strings"

	"backend/internal/apiresponse"
)

const (
	corsAllowedMethods = "GET, POST, OPTIONS"
	corsAllowedHeaders = "Content-Type, Authorization, Idempotency-Key"
)

func corsMiddleware(allowedOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Add("Vary", "Origin")
			if origin != allowedOrigin {
				apiresponse.WriteError(w, http.StatusForbidden, "origin not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)

			requestedMethod := r.Header.Get("Access-Control-Request-Method")
			if r.Method != http.MethodOptions || requestedMethod == "" {
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Add("Vary", "Access-Control-Request-Method")
			w.Header().Add("Vary", "Access-Control-Request-Headers")
			if !isAllowedCORSMethod(requestedMethod) || !areAllowedCORSHeaders(r.Header.Get("Access-Control-Request-Headers")) {
				apiresponse.WriteError(w, http.StatusForbidden, "preflight request not allowed")
				return
			}

			w.Header().Set("Access-Control-Allow-Methods", corsAllowedMethods)
			w.Header().Set("Access-Control-Allow-Headers", corsAllowedHeaders)
			w.WriteHeader(http.StatusNoContent)
		})
	}
}

func isAllowedCORSMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodOptions:
		return true
	default:
		return false
	}
}

func areAllowedCORSHeaders(headers string) bool {
	for _, header := range strings.Split(headers, ",") {
		header = strings.TrimSpace(header)
		if header == "" {
			continue
		}
		if !strings.EqualFold(header, "Content-Type") && !strings.EqualFold(header, "Authorization") && !strings.EqualFold(header, "Idempotency-Key") {
			return false
		}
	}
	return true
}
