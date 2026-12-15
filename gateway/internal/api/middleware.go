package api

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// withMiddleware adds panic recovery and one structured log line per request.
// Bodies are never logged: they can hold health data.
func withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if p := recover(); p != nil {
				slog.Error("panic", "method", r.Method, "pattern", r.Pattern, "panic", p, "stack", string(debug.Stack()))
				writeError(rec, http.StatusInternalServerError, "internal", "internal error")
			}
			slog.Info("request",
				"method", r.Method,
				"pattern", r.Pattern, // route pattern, so no IDs land in logs
				"status", rec.status,
				"duration_ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
	})
}
