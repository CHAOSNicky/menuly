package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

// smtpTimeout bounds one delivery when the context has no earlier deadline.
const smtpTimeout = 30 * time.Second

// SMTP sends through an SMTP server without authentication: Mailpit in local
// development (config refuses the smtp transport in production).
type SMTP struct {
	addr string
	from *mail.Address
}

// NewSMTP returns a sender to the server at addr (host:port) with the given
// From header, such as "Menuly <noreply@menuly.localhost>".
func NewSMTP(addr, from string) (*SMTP, error) {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return nil, fmt.Errorf("notify: smtp address: %w", err)
	}
	f, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("notify: from address: %w", err)
	}
	return &SMTP{addr: addr, from: f}, nil
}

// Send delivers m and returns its Message-ID. An error names the SMTP stage
// and reply code only: the server's text may hold the address.
func (s *SMTP) Send(ctx context.Context, m Message) (string, error) {
	to, err := m.check()
	if err != nil {
		return "", err
	}
	id, data := s.build(to, m)
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, smtpTimeout)
		defer cancel()
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return "", fmt.Errorf("notify: smtp dial: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if d, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(d)
	}
	host, _, _ := net.SplitHostPort(s.addr)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return "", smtpError("greeting", err)
	}
	defer func() { _ = c.Close() }()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return "", smtpError("starttls", err)
		}
	}
	if err := c.Mail(s.from.Address); err != nil { //nolint:gosec // G707: parsed by net/mail in NewSMTP; net/smtp refuses CR and LF too
		return "", smtpError("mail", err)
	}
	if err := c.Rcpt(to); err != nil {
		return "", smtpError("rcpt", err)
	}
	w, err := c.Data()
	if err != nil {
		return "", smtpError("data", err)
	}
	if _, err := w.Write(data); err != nil {
		return "", smtpError("data", err)
	}
	if err := w.Close(); err != nil {
		return "", smtpError("data", err)
	}
	if err := c.Quit(); err != nil {
		return "", smtpError("quit", err)
	}
	return id, nil
}

// smtpError keeps the reply code of a server refusal and drops its text.
func smtpError(stage string, err error) error {
	var te *textproto.Error
	if errors.As(err, &te) {
		return fmt.Errorf("notify: smtp %s: reply %d", stage, te.Code)
	}
	return fmt.Errorf("notify: smtp %s: %w", stage, err)
}

// build returns the Message-ID and the RFC 5322 message: UTF-8 plain text,
// base64-encoded, with CRLF line ends.
func (s *SMTP) build(to string, m Message) (string, []byte) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	domain := s.from.Address[strings.LastIndexByte(s.from.Address, '@')+1:]
	id := "<" + hex.EncodeToString(b) + "@" + domain + ">"

	var buf bytes.Buffer
	header := func(k, v string) { buf.WriteString(k + ": " + v + "\r\n") }
	header("From", s.from.String())
	header("To", "<"+to+">")
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", time.Now().UTC().Format(time.RFC1123Z))
	header("Message-ID", id)
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=UTF-8")
	header("Content-Transfer-Encoding", "base64")
	buf.WriteString("\r\n")
	text := strings.ReplaceAll(strings.ReplaceAll(m.Text, "\r\n", "\n"), "\n", "\r\n")
	enc := base64.StdEncoding.EncodeToString([]byte(text))
	for len(enc) > 76 {
		buf.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	buf.WriteString(enc + "\r\n")
	return id, buf.Bytes()
}
