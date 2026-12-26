package api

import "net/http"

// withEdge: stub for the public-api gates.
func withEdge(cfg Config, next http.Handler) http.Handler { return next }
