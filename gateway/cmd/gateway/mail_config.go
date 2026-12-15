package main

import (
	"fmt"
	netmail "net/mail"
	"os"
	"strconv"
	"strings"

	"sleepplanner/gateway/internal/mail"
)

// loadMail reads SMTP_* (plans/email-auth.md). No SMTP_HOST: mail is off, and
// sign-up and forgot answer 503. A host with a missing or bad value stops the
// gateway; the error names the var, never its value. Only run() calls this:
// the CLI sends no mail, so a bad SMTP_* never stops it.
func loadMail() (*mail.SMTP, error) {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		return nil, nil
	}
	port := 587
	if v := strings.TrimSpace(os.Getenv("SMTP_PORT")); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("SMTP_PORT must be a port number such as 587")
		}
		if p == 465 {
			// Implicit TLS: net/smtp speaks only STARTTLS.
			return nil, fmt.Errorf("SMTP_PORT 465 is not supported; use 587 (STARTTLS)")
		}
		port = p
	}
	m := &mail.SMTP{
		Host:     host,
		Port:     port,
		Username: strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		Password: os.Getenv("SMTP_PASSWORD"),
	}
	if m.Username == "" {
		return nil, fmt.Errorf("SMTP_USERNAME is not set (SMTP_HOST is)")
	}
	if m.Password == "" {
		return nil, fmt.Errorf("SMTP_PASSWORD is not set (SMTP_HOST is)")
	}
	from := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	if from == "" {
		return nil, fmt.Errorf("SMTP_FROM is not set (SMTP_HOST is)")
	}
	addr, err := netmail.ParseAddress(from)
	if err != nil || strings.ContainsAny(from, "\r\n") {
		return nil, fmt.Errorf("SMTP_FROM must be an email address such as planner@example.com")
	}
	m.From = addr.Address
	return m, nil
}
