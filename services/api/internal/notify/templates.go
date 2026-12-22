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

// Template names (templates/<name>.txt). Emails are English only (D-103).
const (
	TemplateInvitation    = "invitation"
	TemplatePasswordReset = "password_reset"
	// TemplateReviewRequested and TemplateChangesRequested carry no item
	// content (D-103): a link, the restaurant's name and a count.
	TemplateReviewRequested  = "review_requested"
	TemplateChangesRequested = "changes_requested"
	// TemplateTranslationChangesRequested carries no translation and no comment.
	TemplateTranslationChangesRequested = "translation_changes_requested"
)

// languageNames are the English names of the translation languages.
var languageNames = map[string]string{"kn": "Kannada", "hi": "Hindi", "ta": "Tamil"}

// A template file is plain text: the subject on the first line, a blank line,
// then the body. A {{/* comment */}} is not sent.
//
//go:embed templates/*.txt
var templateFS embed.FS

var templates = template.Must(parseTemplates())

func parseTemplates() (*template.Template, error) {
	root := template.New("").Option("missingkey=error")
	for _, n := range []string{TemplateInvitation, TemplatePasswordReset, TemplateReviewRequested, TemplateChangesRequested,
		TemplateTranslationChangesRequested} {
		b, err := templateFS.ReadFile("templates/" + n + ".txt")
		if err != nil {
			return nil, err
		}
		if _, err := root.New(n).Parse(string(b)); err != nil {
			return nil, err
		}
	}
	return root, nil
}

// templateData is what a template may use.
type templateData struct {
	Link         string
	ValidMinutes int // the lifetime of a reset link
	ValidDays    int // the lifetime of an invitation link
	// RestaurantName and Count are those of the review emails: the
	// restaurant's display name and the number of items sent.
	RestaurantName string
	Count          int
	// Language is set when what was sent is translations of one language.
	Language string
}

func newTemplateData(link string) templateData {
	return templateData{
		Link:         link,
		ValidMinutes: int(identity.ResetLinkLifetime / time.Minute),
		ValidDays:    int(identity.InvitationLifetime / (24 * time.Hour)),
	}
}

// render returns the subject and body of a template.
func render(name string, data templateData) (subject, body string, err error) {
	t := templates.Lookup(name)
	if t == nil {
		return "", "", fmt.Errorf("notify: no template %s", name)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", "", fmt.Errorf("notify: render %s: %w", name, err)
	}
	subject, body, ok := strings.Cut(buf.String(), "\n\n")
	subject = strings.TrimSpace(subject)
	if !ok || subject == "" || strings.Contains(subject, "\n") || strings.TrimSpace(body) == "" {
		return "", "", fmt.Errorf("notify: template %s has no subject line and body", name)
	}
	return subject, body, nil
}

// Compose builds the message of a template with its link, as the
// notify.auth_email job sends it.
func Compose(name, to, link string) (Message, error) {
	subject, body, err := render(name, newTemplateData(link))
	return Message{To: to, Subject: subject, Text: body}, err
}

// ComposeReview builds the message of a review email: the link to the review
// or the item, the restaurant's display name and the number of items sent.
func ComposeReview(name, to, link, restaurantName string, count int) (Message, error) {
	return composeReview(name, to, link, restaurantName, "", count)
}

// composeReview is ComposeReview for count translations of locale, or for items
// when locale is empty.
func composeReview(name, to, link, restaurantName, locale string, count int) (Message, error) {
	data := newTemplateData(link)
	data.RestaurantName, data.Count, data.Language = restaurantName, count, languageNames[locale]
	subject, body, err := render(name, data)
	return Message{To: to, Subject: subject, Text: body}, err
}
