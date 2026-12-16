package main

import (
	"strings"
	"testing"
)

// G4 (plans/email-auth.md): SMTP_* settings. No host: mail is off, no error.
// A host with a missing or bad value stops the gateway with an error naming
// the var, never holding the password. The CLI's loadConfig never reads them.

const smtpPassword = "s3cret-smtp-pw-9f2c"

func setSMTP(t *testing.T, host, port, user, pw, from string) {
	t.Helper()
	t.Setenv("SMTP_HOST", host)
	t.Setenv("SMTP_PORT", port)
	t.Setenv("SMTP_USERNAME", user)
	t.Setenv("SMTP_PASSWORD", pw)
	t.Setenv("SMTP_FROM", from)
}

func TestLoadMail(t *testing.T) {
	setSMTP(t, "", "", "", "", "")
	if m, err := loadMail(); m != nil || err != nil {
		t.Errorf("no SMTP_HOST: loadMail = %+v, %v; want nil, nil (mail off)", m, err)
	}

	setSMTP(t, "smtp.example.com", "", "planner", smtpPassword, "planner@example.com")
	m, err := loadMail()
	if err != nil || m == nil {
		t.Fatalf("a full setting: loadMail = %v, %v; want a sender", m, err)
	}
	if m.Host != "smtp.example.com" || m.Port != 587 || m.Username != "planner" || m.Password != smtpPassword || m.From != "planner@example.com" || m.RootCAs != nil {
		t.Errorf("loadMail = %+v; want host smtp.example.com, port 587, user planner, the password, from planner@example.com, system roots", *m)
	}

	for _, c := range []struct {
		name                     string
		port, user, pw, from, in string
	}{
		{"no SMTP_FROM", "587", "planner", smtpPassword, "", "SMTP_FROM"},
		{"SMTP_FROM not an address", "587", "planner", smtpPassword, "not an address", "SMTP_FROM"},
		{"SMTP_FROM with a header", "587", "planner", smtpPassword, "a@b.co\r\nBcc: x@y.z", "SMTP_FROM"},
		{"no SMTP_USERNAME", "587", "", smtpPassword, "planner@example.com", "SMTP_USERNAME"},
		{"no SMTP_PASSWORD", "587", "planner", "", "planner@example.com", "SMTP_PASSWORD"},
		{"port 465", "465", "planner", smtpPassword, "planner@example.com", "SMTP_PORT"},
		{"port not a number", "abc", "planner", smtpPassword, "planner@example.com", "SMTP_PORT"},
		{"port 0", "0", "planner", smtpPassword, "planner@example.com", "SMTP_PORT"},
		{"port 65536", "65536", "planner", smtpPassword, "planner@example.com", "SMTP_PORT"},
	} {
		setSMTP(t, "smtp.example.com", c.port, c.user, c.pw, c.from)
		m, err := loadMail()
		if err == nil || !strings.Contains(err.Error(), c.in) {
			t.Errorf("%s: loadMail = %v, %v; want an error naming %s", c.name, m, err, c.in)
			continue
		}
		if strings.Contains(err.Error(), smtpPassword) {
			t.Errorf("%s: the error holds the SMTP_PASSWORD value: %v", c.name, err)
		}
	}

	// The CLI path: a bad SMTP_* value does not stop loadConfig.
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("TOKEN_ENC_KEY", "")
	t.Setenv("CORS_ORIGINS", "")
	setSMTP(t, "smtp.example.com", "465", "planner", smtpPassword, "planner@example.com")
	if _, err := loadConfig(); err != nil {
		t.Errorf("loadConfig with SMTP_PORT=465: %v, want nil (the CLI sends no mail)", err)
	}
}
