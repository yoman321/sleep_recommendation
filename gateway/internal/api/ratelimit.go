package api

import (
	"net/http"
	"time"
)

// limiter: stub for the public-api gates.
type limiter struct{}

// newLimiter: stub for the public-api gates.
func newLimiter(group string, burst int, every time.Duration, maxKeys int, now func() time.Time) *limiter {
	return &limiter{}
}

// allow: stub for the public-api gates.
func (l *limiter) allow(key string) (bool, time.Duration) { return true, 0 }

// limited: stub for the public-api gates.
func (s *Server) limited(pattern string, h http.HandlerFunc) http.HandlerFunc { return h }
