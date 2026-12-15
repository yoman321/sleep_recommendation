package api

import "net/http"

// withCORS: stub for the fe-ready gates; adds no headers yet.
func withCORS(origins []string, next http.Handler) http.Handler { return next }
