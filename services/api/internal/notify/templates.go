package notify

import (
	"bytes"
	"embed"
	"fmt"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
)

// Template names: every email is templates/<name>.<locale>.txt, one for each of
// the four languages (D-139).
const (
	TemplateInvitation    = "invitation"
	TemplatePasswordReset = "password_reset"
	// TemplateChangesRequested carries no item content: a link and the
	// restaurant's name.
	TemplateChangesRequested = "changes_requested"
	// TemplateTranslationChangesRequested carries no translation and no comment.
	TemplateTranslationChangesRequested = "translation_changes_requested"
	// TemplateMenuApproval asks the restaurant to approve its menu;
	// TemplateMenuSentBack tells a team member it came back. Neither carries
	// menu text or a comment.
	TemplateMenuApproval = "menu_approval"
	TemplateMenuSentBack = "menu_sent_back"
	// TemplateTeamChanges tells the Owner what the team changed (D-144): names
	// and kinds of change, with no price, note or person.
	TemplateTeamChanges = "team_changes"
	// TemplateOwnerNotice tells the Owner about the trial, the subscription or
	// Menuly's pause (D-198, D-199): no price and no plan name.
	TemplateOwnerNotice = "owner_notice"
)

// emailLocales are the languages of the emails.
var emailLocales = []string{"en", "kn", "hi", "ta"}

// languageNames are the names of the translation languages in each language of
// the emails.
var languageNames = map[string]map[string]string{
	"en": {"kn": "Kannada", "hi": "Hindi", "ta": "Tamil"},
	"kn": {"kn": "ಕನ್ನಡ", "hi": "ಹಿಂದಿ", "ta": "ತಮಿಳು"},
	"hi": {"kn": "कन्नड़", "hi": "हिन्दी", "ta": "तमिल"},
	"ta": {"kn": "கன்னடம்", "hi": "இந்தி", "ta": "தமிழ்"},
}

// A template file is plain text: the subject on the first line, a blank line,
// then the body. A {{/* comment */}} is not sent.
//
//go:embed templates/*.txt
var templateFS embed.FS

var templates = template.Must(parseTemplates())

func parseTemplates() (*template.Template, error) {
	root := template.New("").Option("missingkey=error")
	var names []string
	for _, locale := range emailLocales {
		for _, n := range []string{TemplateInvitation, TemplatePasswordReset, TemplateChangesRequested,
			TemplateTranslationChangesRequested, TemplateMenuApproval, TemplateMenuSentBack, TemplateTeamChanges,
			TemplateOwnerNotice} {
			names = append(names, n+"."+locale)
		}
	}
	for _, n := range names {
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
	// restaurant's display name and the number of translations sent back.
	RestaurantName string
	Count          int
	// Language is set when what was sent is translations of one language.
	Language string
	// Changes and More are the lines of the team changes email and how many
	// were left out.
	Changes []changeLine
	More    int
	// Kind and Date are those of the notice to the Owner: what it is about and
	// the date it names, written in the reader's language. PausedByMenuly is set
	// for a reminder while Menuly's pause is on.
	Kind, Date     string
	PausedByMenuly bool
}

// changeLine is one subject of the team changes email, named as it is now
// (empty for the menu or restaurant as a whole), with its kind of change.
type changeLine struct{ Name, Kind string }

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

// Compose builds the message of a template with its link in the reader's
// language, as the notify.auth_email job sends it.
func Compose(name, locale, to, link string) (Message, error) {
	return composeReview(name, locale, to, link, "", "", 0)
}

// ComposeReview builds the message of a review email in the reader's language:
// the link to the item or the sheet, the restaurant's display name and a count.
func ComposeReview(name, locale, to, link, restaurantName string, count int) (Message, error) {
	return composeReview(name, locale, to, link, restaurantName, "", count)
}

// composeReview is ComposeReview for count translations into translated, or for
// no translations when translated is empty. A reader whose language the
// templates do not have gets English.
func composeReview(name, locale, to, link, restaurantName, translated string, count int) (Message, error) {
	locale = emailLocale(locale)
	data := newTemplateData(link)
	data.RestaurantName, data.Count, data.Language = restaurantName, count, languageNames[locale][translated]
	subject, body, err := render(name+"."+locale, data)
	return Message{To: to, Subject: subject, Text: body}, err
}

// composeIn builds the message of an email about a restaurant.
func composeIn(name, locale, to, link, restaurantName string) (Message, error) {
	return composeReview(name, locale, to, link, restaurantName, "", 0)
}

// emailLocale is the reader's language, English for one the templates do not
// have.
func emailLocale(locale string) string {
	if !slices.Contains(emailLocales, locale) {
		return emailLocales[0]
	}
	return locale
}
