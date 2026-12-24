package demo

import (
	"strings"
	"time"
)

// Shift moves every date and time in v by n days, so a fixed snapshot sits
// next to today (plans/demo-account.md, Design 2). v is a decoded JSON value:
// maps and slices are walked, and a new value is returned.
//
//   - A string that is exactly a date (YYYY-MM-DD) gets n days.
//   - A string that is an RFC 3339 time gets n days of wall clock in zone, so
//     23:10 stays 23:10 across a change of daylight saving time. It is written
//     back in its own form: "Z" stays UTC; an offset takes the zone's offset on
//     the new date; fractional seconds keep their digits.
//   - Anything else (ids, text, numbers) is not changed.
func Shift(v any, zone *time.Location, n int) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = Shift(e, zone, n)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = Shift(e, zone, n)
		}
		return out
	case string:
		return shiftString(x, zone, n)
	}
	return v
}

func shiftString(s string, zone *time.Location, n int) string {
	if len(s) == len(time.DateOnly) {
		if d, err := time.Parse(time.DateOnly, s); err == nil {
			return d.AddDate(0, 0, n).Format(time.DateOnly)
		}
		return s
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || len(s) < len("2006-01-02T15:04:05Z") {
		return s
	}
	w := t.In(zone)
	moved := time.Date(w.Year(), w.Month(), w.Day()+n, w.Hour(), w.Minute(), w.Second(), w.Nanosecond(), zone)

	layout := "2006-01-02T15:04:05"
	if i := strings.IndexByte(s, '.'); i > 0 {
		digits := 0
		for _, c := range s[i+1:] {
			if c < '0' || c > '9' {
				break
			}
			digits++
		}
		layout += "." + strings.Repeat("0", digits)
	}
	if strings.HasSuffix(s, "Z") {
		return moved.UTC().Format(layout + "Z")
	}
	return moved.Format(layout + "-07:00")
}
