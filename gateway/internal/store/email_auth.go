package store

// Inputs for the /v1/auth/ routes (plans/email-auth.md).

type SignupInput struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Timezone    string `json:"timezone"`
}

// Normalize: stub for the email-auth gates.
func (in *SignupInput) Normalize() error { return nil }

type VerifyInput struct {
	Email    string `json:"email"`
	Code     string `json:"code"`
	Password string `json:"password"`
}

// Normalize: stub for the email-auth gates.
func (in *VerifyInput) Normalize() error { return nil }

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Normalize: stub for the email-auth gates.
func (in *LoginInput) Normalize() error { return nil }

type ForgotInput struct {
	Email string `json:"email"`
}

// Normalize: stub for the email-auth gates.
func (in *ForgotInput) Normalize() error { return nil }

type ResetInput struct {
	Email    string `json:"email"`
	Code     string `json:"code"`
	Password string `json:"password"`
}

// Normalize: stub for the email-auth gates.
func (in *ResetInput) Normalize() error { return nil }
