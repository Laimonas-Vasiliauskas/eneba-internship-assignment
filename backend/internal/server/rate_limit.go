package server

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"backend/internal/apiresponse"
)

const (
	authRequestsPerMinute = 10
	authRateLimitWindow   = time.Minute
)

type rateLimitEntry struct {
	startedAt time.Time
	requests  int
}

type ipRateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	clients map[string]rateLimitEntry
}

func newIPRateLimiter(limit int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		limit:   limit,
		window:  window,
		clients: make(map[string]rateLimitEntry),
	}
}

func (l *ipRateLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, retryAfter := l.allow(clientIP(r.RemoteAddr), time.Now())
		if !allowed {
			seconds := int((retryAfter + time.Second - 1) / time.Second)
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			apiresponse.WriteError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (l *ipRateLimiter) allow(ip string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	for clientIP, entry := range l.clients {
		if !now.Before(entry.startedAt.Add(l.window)) {
			delete(l.clients, clientIP)
		}
	}

	entry, exists := l.clients[ip]
	if !exists {
		l.clients[ip] = rateLimitEntry{startedAt: now, requests: 1}
		return true, 0
	}
	if entry.requests >= l.limit {
		return false, entry.startedAt.Add(l.window).Sub(now)
	}

	entry.requests++
	l.clients[ip] = entry
	return true, 0
}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		if ip := net.ParseIP(remoteAddr); ip != nil {
			return ip.String()
		}
		return remoteAddr
	}

	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return strings.ToLower(host)
}
