package api

import (
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Per-IP limits on the routes anyone can call (plans/public-api.md, D2): the
// five sign-in routes share one bucket per client, and demo start has its own.

// rateGroups maps each limited pattern to its group. Every sign-in route is
// in "auth", so a new one cannot be left unlimited.
var rateGroups = func() map[string]string {
	g := map[string]string{"POST /v1/demo/start": "demo"}
	for p := range authPatterns {
		g[p] = "auth"
	}
	return g
}()

// rateLimits are each group's burst and refill time.
var rateLimits = map[string]struct {
	burst int
	every time.Duration
}{
	"auth": {10, 30 * time.Second},
	"demo": {3, 20 * time.Minute},
}

// rateMaxKeys bounds each group's map, so a flood of new addresses cannot
// grow memory without end.
const rateMaxKeys = 100000

// newLimiters builds one limiter per group.
func newLimiters() map[string]*limiter {
	out := make(map[string]*limiter, len(rateLimits))
	for g, c := range rateLimits {
		out[g] = newLimiter(g, c.burst, c.every, rateMaxKeys, time.Now)
	}
	return out
}

// limited wraps a handler in its group's limit when it is registered, so the
// 429 comes before the body is read, Mail is checked or a hash slot is
// taken. A pattern with no group, or a Server with no limiters, is not
// limited.
func (s *Server) limited(pattern string, h http.HandlerFunc) http.HandlerFunc {
	group := rateGroups[pattern]
	l := s.limiters[group]
	if l == nil {
		return h
	}
	trusted := s.cfg.TrustedProxies
	if trusted == nil {
		trusted = DefaultTrustedProxies
	}
	return func(w http.ResponseWriter, r *http.Request) {
		ok, retry := l.allow(clientKey(r, trusted))
		if ok {
			h(w, r)
			return
		}
		secs := int((retry + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		if group == "auth" {
			// takeSlot's exact bytes, so the sign-in routes keep one 429 body.
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many sign-in tries right now; try again in a moment")
			return
		}
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many demo starts from here. Try again later.")
	}
}

// limiter is a token bucket per key: burst tokens, one back every interval.
type limiter struct {
	group   string
	burst   int
	every   time.Duration
	maxKeys int
	now     func() time.Time

	mu        sync.Mutex
	buckets   map[string]*bucket
	lastSweep time.Time
	lastWarn  time.Time
}

// bucket holds a key's tokens; last is when the next token started to refill.
type bucket struct {
	tokens int
	last   time.Time
}

func newLimiter(group string, burst int, every time.Duration, maxKeys int, now func() time.Time) *limiter {
	return &limiter{group: group, burst: burst, every: every, maxKeys: maxKeys, now: now, buckets: map[string]*bucket{}}
}

// allow takes one token for key. Denied: retry is the time until the next
// token. A new key on a full map is allowed and not stored: a full map must
// never lock out everyone.
func (l *limiter) allow(key string) (bool, time.Duration) {
	ok, retry, warn := l.take(key)
	if warn {
		slog.Warn("rate limit keys full", "group", l.group) // never the key
	}
	return ok, retry
}

func (l *limiter) take(key string) (ok bool, retry time.Duration, warn bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[key]
	if b == nil {
		if len(l.buckets) >= l.maxKeys {
			l.sweep(now)
		}
		if len(l.buckets) >= l.maxKeys {
			if l.lastWarn.IsZero() || now.Sub(l.lastWarn) >= time.Minute {
				l.lastWarn = now
				warn = true
			}
			return true, 0, warn
		}
		l.buckets[key] = &bucket{tokens: l.burst - 1, last: now}
		return true, 0, false
	}
	l.refill(b, now)
	if b.tokens == 0 {
		return false, l.every - now.Sub(b.last), false
	}
	b.tokens--
	return true, 0, false
}

// refill adds the tokens earned since b.last. A full bucket earns nothing,
// so its refill clock restarts at the next token taken.
func (l *limiter) refill(b *bucket, now time.Time) {
	if b.tokens >= l.burst {
		b.last = now
		return
	}
	n := int(now.Sub(b.last) / l.every)
	if n <= 0 {
		return
	}
	b.tokens = min(l.burst, b.tokens+n)
	if b.tokens == l.burst {
		b.last = now
	} else {
		b.last = b.last.Add(time.Duration(n) * l.every)
	}
}

// sweep drops the buckets that have refilled: they hold nothing a new
// bucket would not. At most once a second, so a flood of new keys cannot
// make every request walk the map.
func (l *limiter) sweep(now time.Time) {
	if !l.lastSweep.IsZero() && now.Sub(l.lastSweep) < time.Second {
		return
	}
	l.lastSweep = now
	for k, b := range l.buckets {
		if b.tokens+int(now.Sub(b.last)/l.every) >= l.burst {
			delete(l.buckets, k)
		}
	}
}

// keys lists the keys the limiter stores, sorted; G2 reads it.
func (l *limiter) keys() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, 0, len(l.buckets))
	for k := range l.buckets {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
