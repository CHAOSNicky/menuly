package notify

import (
	"bytes"
	"embed"
	"fmt"
	"strings"
	"text/template"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
)

// Template names; each exists in every locale (templates/<locale>/<name>.txt).
const (
	TemplateInvitation    = "invitation"
	TemplatePasswordReset = "password_reset"
)

// locales are the email languages (D-28): the dashboard languages.
var locales = []string{"en", "kn"}

// A template file is plain text: the subject on the first line, a blank line,
// then the body. A {{/* comment */}} is not sent.
//
//go:embed templates/*/*.txt
var templateFS embed.FS

var templates = template.Must(parseTemplates())

func parseTemplates() (*template.Template, error) {
	root := template.New("").Option("missingkey=error")
	for _, l := range locales {
		for _, n := range []string{TemplateInvitation, TemplatePasswordReset} {
			b, err := templateFS.ReadFile("templates/" + l + "/" + n + ".txt")
			if err != nil {
				return nil, err
			}
			if _, err := root.New(l + "/" + n).Parse(string(b)); err != nil {
				return nil, err
			}
		}
	}
	return root, nil
}

// templateData is what a template may use.
type templateData struct {
	Link         string
	ValidMinutes int // the lifetime of a reset link
	ValidDays    int // the lifetime of an invitation link
}

func newTemplateData(link string) templateData {
	return templateData{
		Link:         link,
		ValidMinutes: int(identity.ResetLinkLifetime / time.Minute),
		ValidDays:    int(identity.InvitationLifetime / (24 * time.Hour)),
	}
}

// render returns the subject and body of a template in a locale.
func render(name, locale string, data templateData) (subject, body string, err error) {
	t := templates.Lookup(locale + "/" + name)
	if t == nil {
		return "", "", fmt.Errorf("notify: no template %s/%s", locale, name)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", "", fmt.Errorf("notify: render %s/%s: %w", locale, name, err)
	}
	subject, body, ok := strings.Cut(buf.String(), "\n\n")
	subject = strings.TrimSpace(subject)
	if !ok || subject == "" || strings.Contains(subject, "\n") || strings.TrimSpace(body) == "" {
		return "", "", fmt.Errorf("notify: template %s/%s has no subject line and body", locale, name)
	}
	return subject, body, nil
}

// bilingualSeparator stands between the English and the Kannada text.
const bilingualSeparator = "\n----\n\n"

// compose builds the message of a template for a user's locale. An
// invitation, sent before the user chose a language, is bilingual: English,
// then Kannada (D-28).
func compose(name, locale, to string, data templateData) (Message, error) {
	if name != TemplateInvitation {
		subject, body, err := render(name, locale, data)
		return Message{To: to, Subject: subject, Text: body}, err
	}
	enSubject, en, err := render(name, "en", data)
	if err != nil {
		return Message{}, err
	}
	knSubject, kn, err := render(name, "kn", data)
	if err != nil {
		return Message{}, err
	}
	subject := enSubject
	if knSubject != enSubject {
		subject += " / " + knSubject
	}
	return Message{To: to, Subject: subject, Text: en + bilingualSeparator + kn}, nil
}

// Compose builds the message of a template with its link, as the
// notify.auth_email job sends it.
func Compose(name, locale, to, link string) (Message, error) {
	return compose(name, locale, to, newTemplateData(link))
}
