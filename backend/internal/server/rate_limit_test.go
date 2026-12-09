package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAuthEndpointsRateLimitByRemoteIPAndIgnoreForwardedFor(t *testing.T) {
	handler := NewRouter(nil, strings.Repeat("x", 32), testCORSOrigin)

	for i := 0; i < 11; i++ {
		path := "/api/auth/login"
		if i%2 == 1 {
			path = "/api/auth/register"
		}
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		request.RemoteAddr = "192.0.2.10:12345"
		request.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i+1))
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		if i < 10 {
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("request %d: expected validation status %d, got %d", i+1, http.StatusBadRequest, recorder.Code)
			}
			continue
		}
		if recorder.Code != http.StatusTooManyRequests {
			t.Fatalf("request %d: expected status %d, got %d", i+1, http.StatusTooManyRequests, recorder.Code)
		}
		if got := recorder.Header().Get("Content-Type"); got != "application/json" {
			t.Fatalf("expected application/json, got %q", got)
		}
		if got := strings.TrimSpace(recorder.Body.String()); got != `{"error":"rate limit exceeded"}` {
			t.Fatalf("unexpected rate-limit error response %q", got)
		}
		retryAfter, err := strconv.Atoi(recorder.Header().Get("Retry-After"))
		if err != nil || retryAfter < 1 || retryAfter > 60 {
			t.Fatalf("expected Retry-After between 1 and 60 seconds, got %q", recorder.Header().Get("Retry-After"))
		}
	}

	otherIPRequest := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{}`))
	otherIPRequest.RemoteAddr = "192.0.2.11:12345"
	otherIPRecorder := httptest.NewRecorder()
	handler.ServeHTTP(otherIPRecorder, otherIPRequest)
	if otherIPRecorder.Code != http.StatusBadRequest {
		t.Fatalf("expected a different IP to have its own rate limit, got %d", otherIPRecorder.Code)
	}
}

func TestIPRateLimiterIsConcurrencySafe(t *testing.T) {
	limiter := newIPRateLimiter(authRequestsPerMinute, authRateLimitWindow)
	var allowed atomic.Int32
	var limited atomic.Int32
	handler := limiter.middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		allowed.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))

	var requests sync.WaitGroup
	for i := 0; i < 100; i++ {
		requests.Add(1)
		go func() {
			defer requests.Done()
			request := httptest.NewRequest(http.MethodPost, "/", nil)
			request.RemoteAddr = "192.0.2.20:12345"
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code == http.StatusTooManyRequests {
				limited.Add(1)
			} else if recorder.Code != http.StatusNoContent {
				t.Errorf("unexpected response status %d", recorder.Code)
			}
		}()
	}
	requests.Wait()

	if got := allowed.Load(); got != authRequestsPerMinute {
		t.Errorf("expected %d allowed requests, got %d", authRequestsPerMinute, got)
	}
	if got := limited.Load(); got != 100-authRequestsPerMinute {
		t.Errorf("expected %d rate-limited requests, got %d", 100-authRequestsPerMinute, got)
	}
}

func TestIPRateLimiterCleansExpiredEntries(t *testing.T) {
	limiter := newIPRateLimiter(1, time.Minute)
	now := time.Now()
	limiter.allow("192.0.2.30", now)
	limiter.allow("192.0.2.31", now)

	allowed, _ := limiter.allow("192.0.2.30", now.Add(time.Minute))
	if !allowed {
		t.Fatal("expected expired client window to allow a new request")
	}
	if len(limiter.clients) != 1 {
		t.Fatalf("expected expired entries to be removed, got %d entries", len(limiter.clients))
	}
	if _, exists := limiter.clients["192.0.2.31"]; exists {
		t.Fatal("expected the other expired client entry to be removed")
	}
}

func TestClientIPUsesRemoteAddressRatherThanForwardedHeaders(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.RemoteAddr = "[2001:db8::1]:12345"
	request.Header.Set("X-Forwarded-For", "203.0.113.99")

	if got := clientIP(request.RemoteAddr); got != "2001:db8::1" {
		t.Fatalf("expected remote IPv6 address, got %q", got)
	}
}
