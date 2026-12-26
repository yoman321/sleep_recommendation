package api

import "net/http"

// withEdge sets the security headers on every answer and caps every body
// (plans/public-api.md, D3 and D4). The headers go on before next runs, so a
// 413, a 429, a 404, a preflight and a recovered panic all carry them. HSTS
// only with PublicURL, which is always https: over plain http it means
// nothing. A declared size over the cap is refused before routing; a body
// with no declared size is cut at the cap as it is read.
func withEdge(cfg Config, next http.Handler) http.Handler {
	hsts := cfg.PublicURL != ""
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if hsts {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if r.ContentLength > maxBodyBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "body is too large (at most 1 MiB)")
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}
