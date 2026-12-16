package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"sleepplanner/gateway/internal/store"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
	// ActionURL is set only when the person must act, e.g. connect Oura again.
	ActionURL string `json:"action_url,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write response", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: msg}})
}

// writeStoreError maps database and validation errors to HTTP responses.
// Anything unexpected is logged and returned as a plain 500.
func writeStoreError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *store.ValidationError
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "no such record")
	case errors.As(err, &ve):
		writeJSON(w, http.StatusBadRequest, errorBody{Error: errorDetail{
			Code: "invalid", Message: ve.Message, Field: ve.Field}})
	case errors.As(err, &pgErr):
		switch pgErr.Code {
		case "23503": // foreign_key_violation
			writeError(w, http.StatusNotFound, "not_found", "a referenced record does not exist (user or linked row)")
		case "23505": // unique_violation
			writeError(w, http.StatusConflict, "conflict", "a record with the same natural key already exists")
		case "23514", "22007", "22008", "22P02", "22003": // check, datetime, invalid text, out of range
			writeError(w, http.StatusBadRequest, "invalid", "value rejected by the database: "+pgErr.Message)
		default:
			internalError(w, r, err)
		}
	default:
		internalError(w, r, err)
	}
}

func internalError(w http.ResponseWriter, r *http.Request, err error) {
	logInternal(r, err)
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}

// logInternal logs a 500's cause. Pattern, not path: paths hold user ids.
func logInternal(r *http.Request, err error) {
	slog.Error("request failed", "method", r.Method, "pattern", r.Pattern, "err", err)
}

// decodeJSON reads a JSON body into v, rejecting unknown fields and trailing data.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", jsonErrorMessage(err))
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "body must hold a single JSON object")
		return false
	}
	return true
}

func jsonErrorMessage(err error) string {
	var typeErr *json.UnmarshalTypeError
	var timeErr *time.ParseError
	var maxErr *http.MaxBytesError
	switch {
	case errors.As(err, &typeErr):
		return fmt.Sprintf("field %q has the wrong type (want %s)", typeErr.Field, typeErr.Type)
	case errors.As(err, &timeErr):
		return "times must be RFC 3339 with an offset, e.g. 2026-12-14T06:30:00Z"
	case errors.As(err, &maxErr):
		return "body is too large"
	case strings.HasPrefix(err.Error(), "json: unknown field"):
		return strings.TrimPrefix(err.Error(), "json: ")
	case errors.Is(err, io.EOF):
		return "body is empty"
	default:
		return "malformed JSON: " + err.Error()
	}
}

// pathUUID reads a UUID path parameter, writing a 400 if it is malformed.
func pathUUID(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	v := r.PathValue(name)
	id, err := uuid.Parse(v)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", name+" must be a UUID")
		return "", false
	}
	return id.String(), true
}

// parseFilter reads ?from=&to=&limit=. from and to accept a date (2026-12-01,
// taken as midnight UTC) or an RFC 3339 time. The range is half-open: [from, to).
func parseFilter(w http.ResponseWriter, r *http.Request) (store.ListFilter, bool) {
	var f store.ListFilter
	q := r.URL.Query()
	for _, p := range []struct {
		name string
		dst  **time.Time
	}{{"from", &f.From}, {"to", &f.To}} {
		raw := q.Get(p.name)
		if raw == "" {
			continue
		}
		t, err := parseTimeParam(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid", p.name+" must be YYYY-MM-DD or RFC 3339")
			return f, false
		}
		*p.dst = &t
	}
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > store.MaxLimit {
			writeError(w, http.StatusBadRequest, "invalid", fmt.Sprintf("limit must be between 1 and %d", store.MaxLimit))
			return f, false
		}
		f.Limit = n
	}
	return f, true
}

func parseTimeParam(s string) (time.Time, error) {
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	return t.UTC(), err
}
