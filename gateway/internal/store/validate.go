package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ValidationError is returned by an input's Normalize method. The API turns it
// into a 400 response naming the field.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

func invalid(field, format string, args ...any) error {
	return &ValidationError{Field: field, Message: fmt.Sprintf(format, args...)}
}

func required(field, v string) error {
	if strings.TrimSpace(v) == "" {
		return invalid(field, "is required")
	}
	return nil
}

func oneOf(field, v string, allowed ...string) error {
	if !slices.Contains(allowed, v) {
		return invalid(field, "must be one of %s", strings.Join(allowed, ", "))
	}
	return nil
}

func optionalOneOf(field string, v *string, allowed ...string) error {
	if v == nil {
		return nil
	}
	return oneOf(field, *v, allowed...)
}

var offsetRE = regexp.MustCompile(`^[+-](0\d|1[0-4]):[0-5]\d$`)

// validTZ accepts an IANA zone name ("Europe/Paris", "UTC") or a fixed UTC offset
// ("+02:00"), since some providers only report the offset.
func validTZ(field, v string) error {
	if err := required(field, v); err != nil {
		return err
	}
	if offsetRE.MatchString(v) {
		return nil
	}
	if _, err := time.LoadLocation(v); err != nil || v == "Local" {
		return invalid(field, "must be an IANA time zone such as America/Toronto, or an offset such as -05:00")
	}
	return nil
}

func validDay(field, v string) error {
	if err := required(field, v); err != nil {
		return err
	}
	if _, err := time.Parse(time.DateOnly, v); err != nil {
		return invalid(field, "must be a date in YYYY-MM-DD form")
	}
	return nil
}

// utcRange checks that both times are set and end is after start, then converts
// both to UTC so everything stored and returned is in UTC.
func utcRange(startField string, start *time.Time, endField string, end *time.Time) error {
	if start.IsZero() {
		return invalid(startField, "is required (RFC 3339, e.g. 2026-12-14T06:30:00Z)")
	}
	if end.IsZero() {
		return invalid(endField, "is required (RFC 3339, e.g. 2026-12-14T06:30:00Z)")
	}
	*start, *end = start.UTC(), end.UTC()
	if !end.After(*start) {
		return invalid(endField, "must be after %s", startField)
	}
	return nil
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func nonNegative(field string, v *int32) error {
	if v != nil && *v < 0 {
		return invalid(field, "must be zero or more")
	}
	return nil
}

func nonNegativeF(field string, v *float64) error {
	if v != nil && *v < 0 {
		return invalid(field, "must be zero or more")
	}
	return nil
}

func optionalUUID(field string, v *string) error {
	if v == nil {
		return nil
	}
	if _, err := uuid.Parse(*v); err != nil {
		return invalid(field, "must be a UUID")
	}
	return nil
}

// jsonObject normalizes an optional JSON object field: absent or null becomes nil
// (the column default, {}, applies), anything else must be an object.
func jsonObject(field string, raw *json.RawMessage) error {
	trimmed := bytes.TrimSpace(*raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*raw = nil
		return nil
	}
	if trimmed[0] != '{' {
		return invalid(field, "must be a JSON object")
	}
	return nil
}

// jsonBoolKey checks that key, if the object has it, is JSON true or false. Run it after
// jsonObject. The error names the field as "field.key".
func jsonBoolKey(field string, raw json.RawMessage, key string) error {
	if raw == nil {
		return nil
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return invalid(field, "must be a JSON object")
	}
	v, ok := keys[key]
	if !ok {
		return nil
	}
	if s := string(bytes.TrimSpace(v)); s != "true" && s != "false" {
		return invalid(field+"."+key, "must be true or false")
	}
	return nil
}

// jsonOrEmpty is used when binding a JSON object column that defaults to {}.
func jsonOrEmpty(raw json.RawMessage) json.RawMessage {
	if raw == nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

// validEmail trims and lowercases an email in place. Only printable ASCII:
// Go and Postgres lowercase it the same way, and net/smtp has no SMTPUTF8.
// One @, a local part, and a dot inside the domain (plans/email-auth.md).
func validEmail(field string, v *string) error {
	s := strings.TrimSpace(*v)
	if s == "" {
		return invalid(field, "is required")
	}
	if len(s) > 254 {
		return invalid(field, "must be at most 254 characters")
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' {
			return invalid(field, "must be a plain email address (ASCII letters, digits and symbols, no spaces)")
		}
	}
	local, domain, ok := strings.Cut(s, "@")
	dot := strings.LastIndexByte(domain, '.')
	if !ok || local == "" || strings.Contains(domain, "@") || dot <= 0 || dot == len(domain)-1 {
		return invalid(field, "must be an email address such as name@example.com")
	}
	*v = strings.ToLower(s)
	return nil
}

// validPassword wants 10 to 128 characters (runes), and nothing else.
func validPassword(field, v string) error {
	if n := utf8.RuneCountInString(v); n < 10 || n > 128 {
		return invalid(field, "must be 10 to 128 characters")
	}
	return nil
}

// validCode wants exactly 6 ASCII digits.
func validCode(field, v string) error {
	if len(v) != 6 || strings.Trim(v, "0123456789") != "" {
		return invalid(field, "must be the 6-digit code from the email")
	}
	return nil
}
