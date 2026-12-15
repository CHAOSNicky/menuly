package notify

import (
	"bufio"
	"context"
	"encoding/base64"
	"mime"
	"net"
	"net/mail"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP is a minimal SMTP server: it accepts one message per connection
// and keeps the envelope and the data. rcptCode, when set, is the reply to
// RCPT TO.
type fakeSMTP struct {
	ln       net.Listener
	mu       sync.Mutex
	from     []string
	rcpt     []string
	data     []string
	rcptCode string
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	return f
}

func (f *fakeSMTP) addr() string { return f.ln.Addr().String() }

func (f *fakeSMTP) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(conn)
	reply := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
	reply("220 fake ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		cmd := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			reply("250 fake")
		case strings.HasPrefix(cmd, "MAIL FROM:"):
			f.mu.Lock()
			f.from = append(f.from, line[len("MAIL FROM:"):])
			f.mu.Unlock()
			reply("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			if f.rcptCode != "" {
				reply(f.rcptCode + " rejected owner@example.test")
				continue
			}
			f.mu.Lock()
			f.rcpt = append(f.rcpt, line[len("RCPT TO:"):])
			f.mu.Unlock()
			reply("250 ok")
		case cmd == "DATA":
			reply("354 go ahead")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.mu.Lock()
			f.data = append(f.data, b.String())
			f.mu.Unlock()
			reply("250 queued")
		case cmd == "RSET", cmd == "NOOP":
			reply("250 ok")
		case cmd == "QUIT":
			reply("221 bye")
			return
		default:
			reply("502 not implemented")
		}
	}
}

func TestSMTPSendsPlainText(t *testing.T) {
	f := newFakeSMTP(t)
	s, err := NewSMTP(f.addr(), "Menuly <noreply@menuly.localhost>")
	if err != nil {
		t.Fatal(err)
	}
	text := "Hello,\nopen https://app.menuly.localhost/reset#token=CHANGE_ME\nಕನ್ನಡ\n"
	id, err := s.Send(context.Background(), Message{To: "owner@example.test", Subject: "Reset ಪಾಸ್\u200cವರ್ಡ್", Text: text})
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.data) != 1 || f.from[0] != "<noreply@menuly.localhost>" || f.rcpt[0] != "<owner@example.test>" {
		t.Fatalf("envelope: from %v rcpt %v, %d messages", f.from, f.rcpt, len(f.data))
	}
	msg, err := mail.ReadMessage(strings.NewReader(f.data[0]))
	if err != nil {
		t.Fatal(err)
	}
	h := msg.Header
	subject, err := new(mime.WordDecoder).DecodeHeader(h.Get("Subject"))
	if err != nil || subject != "Reset ಪಾಸ್\u200cವರ್ಡ್" {
		t.Errorf("subject %q, %v", subject, err)
	}
	if h.Get("To") != "<owner@example.test>" || !strings.Contains(h.Get("From"), "noreply@menuly.localhost") {
		t.Errorf("To %q From %q", h.Get("To"), h.Get("From"))
	}
	if h.Get("Content-Type") != "text/plain; charset=UTF-8" || h.Get("Content-Transfer-Encoding") != "base64" {
		t.Errorf("content headers: %q %q", h.Get("Content-Type"), h.Get("Content-Transfer-Encoding"))
	}
	if h.Get("Message-Id") != id || id == "" {
		t.Errorf("Message-ID %q, returned %q", h.Get("Message-Id"), id)
	}
	body, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(readAll(t, msg)), ""))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.ReplaceAll(string(body), "\r\n", "\n"); got != text {
		t.Errorf("body %q", got)
	}
}

func readAll(t *testing.T, m *mail.Message) string {
	t.Helper()
	var b strings.Builder
	sc := bufio.NewScanner(m.Body)
	for sc.Scan() {
		b.WriteString(sc.Text())
	}
	return b.String()
}

func TestSMTPRefusesHeaderInjection(t *testing.T) {
	f := newFakeSMTP(t)
	s, err := NewSMTP(f.addr(), "Menuly <noreply@menuly.localhost>")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []Message{
		{To: "owner@example.test\r\nBcc: other@example.test", Subject: "x", Text: "x"},
		{To: "owner@example.test", Subject: "x\r\nBcc: other@example.test", Text: "x"},
		{To: "Owner <owner@example.test>, other@example.test", Subject: "x", Text: "x"},
		{To: "", Subject: "x", Text: "x"},
	} {
		if _, err := s.Send(context.Background(), m); err == nil {
			t.Errorf("sent %+v", m)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.data) != 0 {
		t.Fatalf("%d messages reached the server", len(f.data))
	}
}

// A refused recipient gives an error with the reply code only: the server's
// text may hold the address, and the job's error is stored in river_job.
func TestSMTPErrorHoldsNoReplyText(t *testing.T) {
	f := newFakeSMTP(t)
	f.rcptCode = "550"
	s, err := NewSMTP(f.addr(), "Menuly <noreply@menuly.localhost>")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Send(context.Background(), Message{To: "owner@example.test", Subject: "x", Text: "x"})
	if err == nil || !strings.Contains(err.Error(), "550") || strings.Contains(err.Error(), "example.test") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewSMTPValidates(t *testing.T) {
	if _, err := NewSMTP("", "Menuly <noreply@menuly.localhost>"); err == nil {
		t.Error("empty address accepted")
	}
	if _, err := NewSMTP("127.0.0.1:1025", "not an address"); err == nil {
		t.Error("bad from accepted")
	}
}

// TestSMTPToMailpit sends through the local Mailpit (make dev-up). It is
// skipped when SMTP_HOST is unset or nothing answers there.
func TestSMTPToMailpit(t *testing.T) {
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		t.Skip("SMTP_HOST is not set")
	}
	port := os.Getenv("SMTP_PORT")
	if port == "" {
		port = "1025"
	}
	addr := net.JoinHostPort(host, port)
	dialCtx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(dialCtx, "tcp", addr) //nolint:gosec // G704: the local Mailpit named by SMTP_HOST, test only
	if err != nil {
		t.Skipf("no SMTP server at %s", addr)
	}
	_ = conn.Close()
	s, err := NewSMTP(addr, "Menuly <noreply@menuly.localhost>")
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.Send(context.Background(), Message{To: "owner@example.test", Subject: "Menuly test ಕನ್ನಡ", Text: "A test message.\n"})
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("no message ID")
	}
}
