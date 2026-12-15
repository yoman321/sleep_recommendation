// Package mail sends the gateway's sign-in emails (plans/email-auth.md).
package mail

import (
	"context"
	"crypto/x509"
	"errors"
	"time"
)

// Message is one plain-text email.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender sends one message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Format: stub for the email-auth gates.
func (m Message) Format(from string, now time.Time) ([]byte, error) { return nil, nil }

// SMTP sends through an SMTP server with STARTTLS.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	RootCAs  *x509.CertPool // nil: the system roots
}

// Send: stub for the email-auth gates.
func (s *SMTP) Send(ctx context.Context, m Message) error { return errors.New("stub") }
