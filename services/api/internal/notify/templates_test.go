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

// The emails of the onboarding approval exist in four languages (D-139); a
// reader whose language is unknown gets English.
func TestOnboardingTemplatesInFourLanguages(t *testing.T) {
	const link = "https://app.menuly.localhost/r/x/menu/approve"
	for _, name := range []string{TemplateMenuApproval, TemplateMenuSentBack} {
		seen := map[string]bool{}
		for _, locale := range []string{"en", "kn", "hi", "ta"} {
			m, err := composeIn(name, locale, "owner@example.test", link, "Test Cafe")
			if err != nil {
				t.Fatalf("%s %s: %v", name, locale, err)
			}
			if !strings.Contains(m.Subject, "Test Cafe") || !strings.Contains(m.Text, link) || strings.ContainsAny(m.Subject+m.Text, "{}") {
				t.Errorf("%s %s: %+v", name, locale, m)
			}
			seen[m.Text] = true
		}
		if len(seen) != 4 {
			t.Errorf("%s: %d different texts", name, len(seen))
		}
		en, err := composeIn(name, "en", "owner@example.test", link, "Test Cafe")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := composeIn(name, "fr", "owner@example.test", link, "Test Cafe"); err != nil || got != en {
			t.Errorf("%s: an unknown language got %+v, %v", name, got, err)
		}
	}
}
