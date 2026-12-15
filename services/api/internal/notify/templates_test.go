package notify

import (
	"strings"
	"testing"
)

// TestTemplatesComplete: every template has a subject line and a body and
// carries the link.
func TestTemplatesComplete(t *testing.T) {
	const link = "https://app.menuly.localhost/reset#token=CHANGE_ME"
	for _, name := range []string{TemplateInvitation, TemplatePasswordReset} {
		t.Run(name, func(t *testing.T) {
			subject, body, err := render(name, templateData{Link: link})
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(subject) == "" || strings.ContainsAny(subject, "\r\n") {
				t.Errorf("subject %q", subject)
			}
			if strings.TrimSpace(body) == "" || !strings.Contains(body, link) {
				t.Errorf("body %q", body)
			}
			// A {{/* comment */}} is dropped by the template engine: neither its
			// markers nor an unparsed action may reach the email.
			if strings.ContainsAny(subject+body, "{}") || strings.Contains(subject+body, "/*") || strings.Contains(subject+body, "*/") {
				t.Error("a template comment reached the email")
			}
		})
	}
}

func TestRenderUnknownTemplate(t *testing.T) {
	if _, _, err := render("welcome", templateData{Link: "https://app.menuly.localhost/reset#token=CHANGE_ME"}); err == nil {
		t.Error("an unknown template rendered")
	}
}

// Emails are English only (D-103): the message is the English template once,
// with no second-language part.
func TestEmailsAreEnglishOnly(t *testing.T) {
	const link = "https://app.menuly.localhost/invite#token=CHANGE_ME"
	for _, name := range []string{TemplateInvitation, TemplatePasswordReset} {
		subject, en, err := render(name, templateData{Link: link})
		if err != nil {
			t.Fatal(err)
		}
		m, err := Compose(name, "owner@example.test", link)
		if err != nil {
			t.Fatal(err)
		}
		if m.Subject != subject || strings.Contains(m.Text, "----") || strings.Count(m.Text, link) != 1 || !strings.Contains(m.Text, strings.SplitN(en, "\n", 2)[0]) {
			t.Errorf("%s message %+v", name, m)
		}
	}
}
