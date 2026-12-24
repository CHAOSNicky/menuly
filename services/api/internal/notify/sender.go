// Package notify sends email: the Sender implementations (SMTP to Mailpit
// locally, SES in production), the plain-text templates in the four languages
// (D-139), and the notify.auth_email job that mints and sends the links of
// password resets and invitations (doc 03 §9).
package notify

import (
	"context"
	"errors"
	"net/mail"
	"strings"
)

// Message is one plain-text email to one recipient.
type Message struct {
	To      string // a bare address
	Subject string
	Text    string
}

// Sender delivers a message and returns the provider's message ID.
type Sender interface {
	Send(ctx context.Context, m Message) (providerMessageID string, err error)
}

// errBadMessage: a recipient that is not one bare address, or a subject with
// a line break (header injection).
var errBadMessage = errors.New("notify: invalid message")

// check returns the message's recipient address, refusing anything but one
// address without a display name, and subjects with line breaks.
func (m Message) check() (string, error) {
	if strings.ContainsAny(m.To, "\r\n") || strings.ContainsAny(m.Subject, "\r\n") || m.Text == "" {
		return "", errBadMessage
	}
	a, err := mail.ParseAddress(m.To)
	if err != nil || a.Name != "" || a.Address != strings.TrimSpace(m.To) {
		return "", errBadMessage
	}
	return a.Address, nil
}
