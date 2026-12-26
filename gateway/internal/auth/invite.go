package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
)

// Invite codes (plans/public-api.md, D7): 80 random bits as 16 Crockford
// base32 characters. The alphabet has no I, L, O or U, so a code read aloud
// or typed by hand is hard to get wrong.
var inviteEncoding = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// NewInviteCode makes a code, shown as XXXX-XXXX-XXXX-XXXX, and the hash to
// store for it.
func NewInviteCode() (shown string, hash []byte, err error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	canon := inviteEncoding.EncodeToString(b) // 10 bytes: exactly 16 characters
	shown = canon[0:4] + "-" + canon[4:8] + "-" + canon[8:12] + "-" + canon[12:16]
	return shown, HashInviteCode(canon), nil
}

// HashInviteCode is the SHA-256 of the 16 characters, with no dashes. Unsalted,
// like API tokens: 80 random bits cannot be guessed back, and the hash must be
// stable to look it up.
func HashInviteCode(canon string) []byte {
	sum := sha256.Sum256([]byte(canon))
	return sum[:]
}
