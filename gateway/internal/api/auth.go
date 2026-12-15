package api

import "net/http"

// handle registers a route that needs the owner's API token (plans/api-auth.md).
// Stub: registers with no check yet.
func (s *Server) handle(pattern string, h http.HandlerFunc) {
	s.mux.HandleFunc(pattern, h)
}
