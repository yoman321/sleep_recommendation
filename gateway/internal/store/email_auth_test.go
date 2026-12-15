package store

import (
	"fmt"
	"strings"
	"testing"
)

// G2 (plans/email-auth.md): inputs of the /v1/auth/ routes. Email is trimmed,
// lowercased, printable ASCII, at most 254 bytes; password 10 to 128 runes;
// code exactly 6 ASCII digits; a sign-up's zone goes through UserInput's check.

const goodCode = "123456"
const goodPassword = "ten chars!"

func wantField(t *testing.T, what string, err error, field string) {
	t.Helper()
	ve, ok := err.(*ValidationError)
	if !ok || ve.Field != field {
		t.Errorf("%s: err = %v, want a ValidationError on %q", what, err, field)
	}
}

func TestEmailAuthInputs(t *testing.T) {
	in := SignupInput{Email: " Ann@Example.COM "}
	if err := in.Normalize(); err != nil {
		t.Fatalf("signup %q: %v", " Ann@Example.COM ", err)
	}
	if in.Email != "ann@example.com" {
		t.Errorf("email = %q, want ann@example.com", in.Email)
	}

	long := strings.Repeat("a", 255-len("@example.com")) + "@example.com"
	if len(long) != 255 {
		t.Fatalf("fixture is %d bytes, want 255", len(long))
	}
	for _, bad := range []string{"", "a@b", "a@@b.c", "a b@c.d", "a@b.c\r\nBcc: x@y.z", "ä@x.com", long} {
		s := SignupInput{Email: bad}
		wantField(t, "signup email "+strings.ReplaceAll(bad, "\r\n", `\r\n`), s.Normalize(), "email")
		l := LoginInput{Email: bad, Password: goodPassword}
		wantField(t, "login email "+strings.ReplaceAll(bad, "\r\n", `\r\n`), l.Normalize(), "email")
		f := ForgotInput{Email: bad}
		wantField(t, "forgot email "+strings.ReplaceAll(bad, "\r\n", `\r\n`), f.Normalize(), "email")
		v := VerifyInput{Email: bad, Code: goodCode, Password: goodPassword}
		wantField(t, "verify email "+strings.ReplaceAll(bad, "\r\n", `\r\n`), v.Normalize(), "email")
		r := ResetInput{Email: bad, Code: goodCode, Password: goodPassword}
		wantField(t, "reset email "+strings.ReplaceAll(bad, "\r\n", `\r\n`), r.Normalize(), "email")
	}

	for _, n := range []int{9, 129} {
		pw := strings.Repeat("p", n)
		v := VerifyInput{Email: "a@b.co", Code: goodCode, Password: pw}
		wantField(t, fmt.Sprintf("verify password of %d runes", n), v.Normalize(), "password")
		r := ResetInput{Email: "a@b.co", Code: goodCode, Password: pw}
		wantField(t, fmt.Sprintf("reset password of %d runes", n), r.Normalize(), "password")
	}
	// 10 runes, 20 bytes: the rule counts runes, not bytes.
	ten := strings.Repeat("é", 10)
	for _, pw := range []string{ten, strings.Repeat("p", 128)} {
		v := VerifyInput{Email: "a@b.co", Code: goodCode, Password: pw}
		if err := v.Normalize(); err != nil {
			t.Errorf("verify with a password of %d runes: %v, want nil", len([]rune(pw)), err)
		}
	}

	for _, bad := range []string{"12345", "1234567", "12a456"} {
		v := VerifyInput{Email: "a@b.co", Code: bad, Password: goodPassword}
		wantField(t, "verify code "+bad, v.Normalize(), "code")
		r := ResetInput{Email: "a@b.co", Code: bad, Password: goodPassword}
		wantField(t, "reset code "+bad, r.Normalize(), "code")
	}

	s := SignupInput{Email: "a@b.co", Timezone: "Mars/Base"}
	wantField(t, "signup timezone Mars/Base", s.Normalize(), "timezone")
}
