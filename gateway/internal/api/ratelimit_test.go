package api

import (
	"slices"
	"strconv"
	"testing"
	"time"
)

// G2 (plans/public-api.md, D2): the per-IP token bucket, on a fake clock.

// fakeClock is the limiter's clock; tests move it by hand.
type fakeClock struct{ t time.Time }

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

// wantAllow calls allow once and checks the answer; want retry only on a denial.
func wantAllow(t *testing.T, l *limiter, step, key string, wantOK bool, wantRetry time.Duration) {
	t.Helper()
	ok, retry := l.allow(key)
	if ok != wantOK {
		t.Errorf("%s: allow(%q) ok = %v, want %v", step, key, ok, wantOK)
		return
	}
	if !wantOK && retry != wantRetry {
		t.Errorf("%s: allow(%q) retry = %v, want %v", step, key, retry, wantRetry)
	}
}

func TestLimiterAuthBurst(t *testing.T) {
	clock := newFakeClock()
	l := newLimiter("auth", 10, 30*time.Second, 100000, clock.now)
	for i := 1; i <= 10; i++ {
		wantAllow(t, l, "call "+strconv.Itoa(i), "a", true, 0)
	}
	wantAllow(t, l, "call 11", "a", false, 30*time.Second)
	wantAllow(t, l, "another key", "b", true, 0)

	clock.advance(29 * time.Second)
	wantAllow(t, l, "+29 s", "a", false, time.Second)

	clock.advance(time.Second)
	wantAllow(t, l, "+30 s, first", "a", true, 0)
	wantAllow(t, l, "+30 s, second", "a", false, 30*time.Second)
}

// A full map fails open: the new key is allowed and not stored, until a
// sweep (at most once a second) drops the buckets that have refilled.
func TestLimiterFullMapFailsOpen(t *testing.T) {
	clock := newFakeClock()
	l := newLimiter("auth", 10, 30*time.Second, 2, clock.now)
	logLines(t) // the "keys full" warning is G8's; keep it out of the output
	wantAllow(t, l, "a's first", "a", true, 0)
	wantAllow(t, l, "b's first", "b", true, 0)
	for i := 1; i <= 20; i++ {
		wantAllow(t, l, "full map, c call "+strconv.Itoa(i), "c", true, 0)
	}
	if got, want := l.keys(), []string{"a", "b"}; !slices.Equal(got, want) {
		t.Errorf("after 20 calls of c on a full map: keys %q, want %q", got, want)
	}

	clock.advance(30 * time.Second) // a and b are full again
	wantAllow(t, l, "+30 s, c stored", "c", true, 0)
	for i := 1; i <= 9; i++ {
		wantAllow(t, l, "+30 s, c call "+strconv.Itoa(i+1), "c", true, 0)
	}
	wantAllow(t, l, "+30 s, c call 11", "c", false, 30*time.Second)
	keys := l.keys()
	if len(keys) > 2 {
		t.Errorf("after the sweep: %d keys %q, want at most 2", len(keys), keys)
	}
	if !slices.Contains(keys, "c") {
		t.Errorf("after the sweep: keys %q, want c stored", keys)
	}
}

func TestLimiterDemo(t *testing.T) {
	clock := newFakeClock()
	l := newLimiter("demo", 3, 20*time.Minute, 100000, clock.now)
	for i := 1; i <= 3; i++ {
		wantAllow(t, l, "demo call "+strconv.Itoa(i), "a", true, 0)
	}
	wantAllow(t, l, "demo call 4", "a", false, 1200*time.Second)
}
