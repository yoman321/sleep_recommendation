package store

import (
	"errors"
	"strings"
	"testing"
)

// G11 (plans/public-api.md, D7): SignupInput.Normalize reads an invite code
// the Crockford way (spaces and dashes dropped, upper case, O as 0, I and L
// as 1), and refuses one over 64 characters before that. No other format
// rule: a wrong code is the signup 403, not a 400.

func signupWithInvite(code string) SignupInput {
	return SignupInput{Email: "g11@example.com", DisplayName: "g11", Timezone: "UTC", InviteCode: code}
}

func TestSignupInviteCodeNormalize(t *testing.T) {
	in := signupWithInvite(" abcd-efgh ijkl-mnop ")
	if err := in.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if in.InviteCode != "ABCDEFGH1JK1MN0P" {
		t.Errorf("invite_code %q, want %q", in.InviteCode, "ABCDEFGH1JK1MN0P")
	}

	for _, long := range []string{strings.Repeat("A", 65), strings.Repeat("ABCD-", 13)} {
		in := signupWithInvite(long)
		err := in.Normalize()
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != "invite_code" {
			t.Errorf("invite_code of %d characters (%q): error %v, want a ValidationError naming invite_code", len(long), long, err)
		}
	}

	// Guard: 64 characters, and none, pass (no format rule).
	for _, ok := range []string{strings.Repeat("A", 64), ""} {
		in := signupWithInvite(ok)
		if err := in.Normalize(); err != nil {
			t.Errorf("invite_code of %d characters: %v, want no error", len(ok), err)
		}
	}
}
