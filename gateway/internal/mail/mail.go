// Package mail sends the gateway's sign-in emails (plans/email-auth.md):
// plain text, through an SMTP server with STARTTLS and a checked certificate.
package mail

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Message is one plain-text email.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender sends one message. The gateway's is *SMTP; tests use a fake.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Format writes the message with six headers and CRLF line ends. A CR or LF
// in From, To or Subject is an error: it could add a header (a Bcc, say).
func (m Message) Format(from string, now time.Time) ([]byte, error) {
	for name, v := range map[string]string{"From": from, "To": m.To, "Subject": m.Subject} {
		if strings.ContainsAny(v, "\r\n") {
			return nil, fmt.Errorf("mail: %s holds a line break", name)
		}
	}
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + m.To + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", m.Subject) + "\r\n")
	b.WriteString("Date: " + now.Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	body := strings.ReplaceAll(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\r", "\n")
	b.WriteString(strings.ReplaceAll(strings.TrimRight(body, "\n"), "\n", "\r\n"))
	b.WriteString("\r\n")
	return []byte(b.String()), nil
}

// SMTP sends through one SMTP server on port 587 (STARTTLS). It never sends
// in clear: no STARTTLS, or a certificate that does not check out for Host,
// is an error before AUTH, so the password never leaves unprotected.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string         // a bare address
	RootCAs  *x509.CertPool // nil: the system roots. Tests set a test CA.
}

// sendTimeout bounds one whole send. smtp.SendMail has none, so it is not used.
const sendTimeout = 20 * time.Second

func (s *SMTP) Send(ctx context.Context, m Message) error {
	msg, err := m.Format(s.From, time.Now())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		return err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(dl); err != nil {
			return err
		}
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); !ok {
		return errors.New("mail: the SMTP server does not offer STARTTLS")
	}
	if err := c.StartTLS(&tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12, RootCAs: s.RootCAs}); err != nil {
		return err
	}
	if err := c.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
		return err
	}
	if err := c.Mail(s.From); err != nil {
		return err
	}
	if err := c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
