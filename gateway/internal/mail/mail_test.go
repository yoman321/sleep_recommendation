package mail

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/mail"
	"net/textproto"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// G3 (plans/email-auth.md): Format writes six headers and CRLF lines, and
// refuses a header with CR or LF. Send needs STARTTLS with a checked
// certificate before it sends AUTH: no STARTTLS or a certificate for another
// name → an error, and the server never sees AUTH, MAIL or DATA.

var msg = Message{To: "ann@example.com", Subject: "Your sleep planner code", Body: "Your code is 123456. It works for 15 minutes."}

func TestFormat(t *testing.T) {
	now := time.Date(2026, 12, 15, 21, 4, 5, 0, time.UTC)
	b, err := msg.Format("planner@example.com", now)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	s := string(b)
	if strings.Contains(strings.ReplaceAll(s, "\r\n", ""), "\n") || strings.Contains(strings.ReplaceAll(s, "\r\n", ""), "\r") {
		t.Errorf("a line does not end in CRLF: %q", s)
	}
	head, body, ok := strings.Cut(s, "\r\n\r\n")
	if !ok {
		t.Fatalf("no blank line between headers and body: %q", s)
	}
	var names []string
	for _, l := range strings.Split(head, "\r\n") {
		name, _, _ := strings.Cut(l, ":")
		names = append(names, name)
	}
	want := []string{"From", "To", "Subject", "Date", "MIME-Version", "Content-Type"}
	if !slices.Equal(names, want) {
		t.Errorf("headers %q, want %q", names, want)
	}
	if !strings.Contains(head, "Content-Type: text/plain; charset=UTF-8") {
		t.Errorf("no plain-text UTF-8 content type in %q", head)
	}
	parsed, err := mail.ReadMessage(strings.NewReader(s))
	if err != nil {
		t.Fatalf("not a valid message: %v", err)
	}
	if d, err := parsed.Header.Date(); err != nil || !d.Equal(now) {
		t.Errorf("Date header = %v, %v; want %v", d, err, now)
	}
	if !strings.Contains(body, "123456") {
		t.Errorf("body %q does not hold the code", body)
	}

	for _, bad := range []string{"ann@example.com\r\nBcc: x@y.z", "ann@example.com\nBcc: x@y.z", "ann@example.com\rBcc: x@y.z"} {
		m := msg
		m.To = bad
		if b, err := m.Format("planner@example.com", now); err == nil {
			t.Errorf("Format with To %q = %q, nil; want an error", bad, b)
		}
		if b, err := msg.Format(bad, now); err == nil {
			t.Errorf("Format with From %q = %q, nil; want an error", bad, b)
		}
	}
}

// --- a fake SMTP server --------------------------------------------------------

type fakeSMTP struct {
	addr string
	done chan struct{}
	mu   sync.Mutex
	cmds []string // the verb of every command, in order
	data []string // the DATA lines, dot-unstuffed
}

func (f *fakeSMTP) count(verb string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.cmds {
		if c == verb {
			n++
		}
	}
	return n
}

// startSMTP serves one connection. tlsCfg nil: STARTTLS is not offered.
func startSMTP(t *testing.T, tlsCfg *tls.Config) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeSMTP{addr: ln.Addr().String(), done: make(chan struct{})}
	go func() {
		defer close(f.done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { conn.Close() }()
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		tp := textproto.NewConn(conn)
		tp.PrintfLine("220 fake ESMTP")
		tlsOn := false
		for {
			line, err := tp.ReadLine()
			if err != nil {
				return
			}
			verb, _, _ := strings.Cut(line, " ")
			verb = strings.ToUpper(verb)
			if i := strings.Index(verb, ":"); i >= 0 {
				verb = verb[:i]
			}
			f.mu.Lock()
			f.cmds = append(f.cmds, verb)
			f.mu.Unlock()
			switch verb {
			case "EHLO", "HELO":
				if tlsCfg != nil && !tlsOn {
					tp.PrintfLine("250-fake\r\n250-STARTTLS\r\n250 AUTH PLAIN")
				} else {
					tp.PrintfLine("250-fake\r\n250 AUTH PLAIN")
				}
			case "STARTTLS":
				if tlsCfg == nil {
					tp.PrintfLine("502 no")
					continue
				}
				tp.PrintfLine("220 go ahead")
				tc := tls.Server(conn, tlsCfg)
				if err := tc.Handshake(); err != nil {
					return
				}
				conn, tp, tlsOn = tc, textproto.NewConn(tc), true
			case "AUTH":
				tp.PrintfLine("235 ok")
			case "MAIL", "RCPT":
				tp.PrintfLine("250 ok")
			case "DATA":
				tp.PrintfLine("354 go ahead")
				lines, err := tp.ReadDotLines()
				if err != nil {
					return
				}
				f.mu.Lock()
				f.data = lines
				f.mu.Unlock()
				tp.PrintfLine("250 ok")
			case "QUIT":
				tp.PrintfLine("221 bye")
				return
			default:
				tp.PrintfLine("502 no")
			}
		}
	}()
	return f
}

func (f *fakeSMTP) wait(t *testing.T) {
	t.Helper()
	select {
	case <-f.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the fake SMTP server did not finish")
	}
}

// testCA makes a CA and a server certificate for host, signed by it.
func testCA(t *testing.T, host string) (*x509.CertPool, tls.Certificate) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "gate CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, _ := x509.ParseCertificate(caDER)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(caCert)
	return pool, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func sender(t *testing.T, addr string, roots *x509.CertPool) *SMTP {
	t.Helper()
	_, port, _ := net.SplitHostPort(addr)
	var p int
	for _, c := range port {
		p = p*10 + int(c-'0')
	}
	return &SMTP{Host: "localhost", Port: p, Username: "planner", Password: "smtp-secret", From: "planner@example.com", RootCAs: roots}
}

func TestSendNeedsSTARTTLS(t *testing.T) {
	roots, _ := testCA(t, "localhost")
	srv := startSMTP(t, nil)
	err := sender(t, srv.addr, roots).Send(context.Background(), msg)
	srv.wait(t)
	if err == nil {
		t.Errorf("Send to a server with no STARTTLS = nil, want an error")
	}
	for _, v := range []string{"AUTH", "MAIL", "DATA"} {
		if n := srv.count(v); n != 0 {
			t.Errorf("the server got %d %s, want 0", n, v)
		}
	}
}

func TestSendGood(t *testing.T) {
	roots, cert := testCA(t, "localhost")
	srv := startSMTP(t, &tls.Config{Certificates: []tls.Certificate{cert}})
	s := sender(t, srv.addr, roots)
	before := time.Now()
	err := s.Send(context.Background(), msg)
	srv.wait(t)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	for v, want := range map[string]int{"STARTTLS": 1, "AUTH": 1, "MAIL": 1, "RCPT": 1, "DATA": 1} {
		if n := srv.count(v); n != want {
			t.Errorf("the server got %d %s, want %d", n, v, want)
		}
	}
	want, err := msg.Format(s.From, before)
	if err != nil {
		t.Fatal(err)
	}
	wantLines := strings.Split(strings.TrimSuffix(string(want), "\r\n"), "\r\n")
	srv.mu.Lock()
	got := srv.data
	srv.mu.Unlock()
	if len(got) != len(wantLines) {
		t.Fatalf("DATA has %d lines %q, want %d %q", len(got), got, len(wantLines), wantLines)
	}
	for i := range got {
		if strings.HasPrefix(wantLines[i], "Date: ") && strings.HasPrefix(got[i], "Date: ") {
			continue // sent with the clock of the moment
		}
		if got[i] != wantLines[i] {
			t.Errorf("DATA line %d = %q, want %q", i, got[i], wantLines[i])
		}
	}
}

func TestSendWrongCertName(t *testing.T) {
	roots, cert := testCA(t, "other.example")
	srv := startSMTP(t, &tls.Config{Certificates: []tls.Certificate{cert}})
	err := sender(t, srv.addr, roots).Send(context.Background(), msg)
	srv.wait(t)
	if err == nil {
		t.Errorf("Send to a server with a certificate for other.example = nil, want an error")
	}
	if n := srv.count("AUTH"); n != 0 {
		t.Errorf("the server got %d AUTH, want 0", n)
	}
}
