// Package auth seals provider tokens and runs the OAuth flows.
package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

// KeySize is the AES-256 key length in bytes.
const KeySize = 32

// Sealer encrypts tokens with AES-256-GCM, so the database never holds them in plain text.
type Sealer struct{ aead cipher.AEAD }

// NewSealer takes the raw 32-byte key (TOKEN_ENC_KEY after base64 decoding).
// Any other length is refused rather than silently picking AES-128 or AES-192.
func NewSealer(key []byte) (*Sealer, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("token key must be %d bytes, got %d", KeySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

// Seal returns a random 12-byte nonce followed by the ciphertext and GCM tag.
// A random nonce per seal means the same token never seals to the same bytes.
func (s *Sealer) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(plain)+s.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, plain, nil), nil
}

// errOpen hides why opening failed (wrong key, tampering, truncation): the
// caller can do nothing different, and the reason must not leak.
var errOpen = errors.New("sealed token could not be opened")

// Open reverses Seal. On failure it returns no bytes.
func (s *Sealer) Open(sealed []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n+s.aead.Overhead() {
		return nil, errOpen
	}
	plain, err := s.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return nil, errOpen
	}
	return plain, nil
}
