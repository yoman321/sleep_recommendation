package auth

// PasswordIter is the PBKDF2-HMAC-SHA256 round count for new passwords (plans/email-auth.md).
const PasswordIter = 600000

// PasswordHash is a stored password: the PBKDF2 key, its salt and round count.
type PasswordHash struct {
	Hash []byte
	Salt []byte
	Iter int
}

// HashPassword: stub for the email-auth gates.
func HashPassword(pw string) (PasswordHash, error) { return PasswordHash{}, nil }

// CheckPassword: stub for the email-auth gates.
func CheckPassword(pw string, ph PasswordHash) bool { return false }

// DummyCheck: stub for the email-auth gates.
func DummyCheck(pw string) {}
