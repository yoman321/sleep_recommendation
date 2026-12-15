package auth

// NewEmailCode: stub for the email-auth gates.
func NewEmailCode() (code string, salt, hash []byte, err error) { return "", nil, nil, nil }

// CheckEmailCode: stub for the email-auth gates.
func CheckEmailCode(code string, salt, hash []byte) bool { return false }
