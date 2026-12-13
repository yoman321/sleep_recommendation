package auth

import (
	"bytes"
	"crypto/rand"
	"testing"
)

// G1 (plans/oura-ingest.md): the Sealer.

func newKey(t *testing.T, n int) []byte {
	t.Helper()
	k := make([]byte, n)
	if _, err := rand.Read(k); err != nil {
		t.Fatal(err)
	}
	return k
}

func newSealer(t *testing.T) *Sealer {
	t.Helper()
	s, err := NewSealer(newKey(t, 32))
	if err != nil {
		t.Fatalf("NewSealer with a 32-byte key: %v", err)
	}
	return s
}

// A token-like secret, long enough that a leak of any part of it would show.
var plainToken = []byte("oura-access-token-4f9c2e7a1b8d6053c0ffee11deadbeef")

func TestSealerRoundTrip(t *testing.T) {
	s := newSealer(t)
	sealed, err := s.Seal(plainToken)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	// 12-byte nonce + ciphertext (same length as the plain text) + 16-byte GCM tag.
	if want := 12 + len(plainToken) + 16; len(sealed) != want {
		t.Errorf("sealed length = %d, want %d", len(sealed), want)
	}
	got, err := s.Open(sealed)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !bytes.Equal(got, plainToken) {
		t.Errorf("Open(Seal(p)) = %q, want %q", got, plainToken)
	}
}

func TestSealerHidesPlainText(t *testing.T) {
	s := newSealer(t)
	sealed, err := s.Seal(plainToken)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if len(sealed) == 0 {
		t.Fatal("Seal returned 0 bytes")
	}
	if bytes.Contains(sealed, plainToken) {
		t.Fatal("sealed bytes contain the whole plain text")
	}
	// Invariant 1: no plain-text substring either. 8 bytes is long enough that
	// random ciphertext matching it by chance is about 1 in 10^17.
	const w = 8
	for i := 0; i+w <= len(plainToken); i++ {
		if bytes.Contains(sealed, plainToken[i:i+w]) {
			t.Errorf("sealed bytes contain plain-text bytes %d..%d %q", i, i+w, plainToken[i:i+w])
		}
	}
}

func TestSealerTwoSealsDiffer(t *testing.T) {
	s := newSealer(t)
	a, err := s.Seal(plainToken)
	if err != nil {
		t.Fatalf("Seal 1: %v", err)
	}
	b, err := s.Seal(plainToken)
	if err != nil {
		t.Fatalf("Seal 2: %v", err)
	}
	if len(a) < 12 || len(b) < 12 {
		t.Fatalf("sealed lengths %d and %d, want at least 12 (the nonce)", len(a), len(b))
	}
	if bytes.Equal(a, b) {
		t.Error("two seals of the same input are identical")
	}
	if bytes.Equal(a[:12], b[:12]) {
		t.Error("two seals reuse the same 12-byte nonce")
	}
}

func TestSealerOtherKeyFails(t *testing.T) {
	s := newSealer(t)
	other := newSealer(t)
	sealed, err := s.Seal(plainToken)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	// The right key must open it, so the failure below is about the key.
	if _, err := s.Open(sealed); err != nil {
		t.Fatalf("Open with the right key: %v", err)
	}
	got, err := other.Open(sealed)
	if err == nil {
		t.Fatalf("Open with another key succeeded, returned %d bytes", len(got))
	}
	if len(got) != 0 {
		t.Errorf("Open with another key returned %d bytes with its error, want 0", len(got))
	}
}

func TestSealerKeyLength(t *testing.T) {
	// A 32-byte key works, so the refusals below are about length.
	if _, err := NewSealer(newKey(t, 32)); err != nil {
		t.Fatalf("NewSealer with a 32-byte key: %v", err)
	}
	for _, n := range []int{31, 33} {
		s, err := NewSealer(newKey(t, n))
		if err == nil {
			t.Errorf("NewSealer accepted a %d-byte key", n)
		}
		if s != nil {
			t.Errorf("NewSealer with a %d-byte key returned a non-nil Sealer", n)
		}
	}
}
