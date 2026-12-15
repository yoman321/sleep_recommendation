package api

import (
	"net/http"
	"testing"
)

// G15 (plans/api-auth.md): a protected route without {userID} cannot be registered.

func TestHandleFailsClosed(t *testing.T) {
	h := func(http.ResponseWriter, *http.Request) {}
	panics := func(pattern string) (p bool) {
		s := &Server{mux: http.NewServeMux()}
		defer func() { p = recover() != nil }()
		s.handle(pattern, h)
		return false
	}
	if !panics("GET /v1/things") {
		t.Errorf(`handle("GET /v1/things") registered a protected route with no {userID}; want a panic`)
	}
	if panics("GET /v1/users/{userID}/things") {
		t.Errorf(`handle("GET /v1/users/{userID}/things") panicked; want it registered`)
	}
}
