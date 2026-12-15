package notify

import (
	"strings"
	"testing"
)

// TestTemplatesComplete: every template exists in en and kn, has a subject
// line and a body, and carries the link. The Kannada text is the founder's
// (D-28); until it arrives the kn files hold the English text.
func TestTemplatesComplete(t *testing.T) {
	const link = "https://app.menuly.localhost/reset#token=CHANGE_ME"
	for _, name := range []string{TemplateInvitation, TemplatePasswordReset} {
		for _, locale := range []string{"en", "kn"} {
			t.Run(name+"/"+locale, func(t *testing.T) {
				subject, body, err := render(name, locale, templateData{Link: link})
				if err != nil {
					t.Fatal(err)
				}
				if strings.TrimSpace(subject) == "" || strings.ContainsAny(subject, "\r\n") {
					t.Errorf("subject %q", subject)
				}
				if strings.TrimSpace(body) == "" || !strings.Contains(body, link) {
					t.Errorf("body %q", body)
				}
				if strings.Contains(body, "D-28") || strings.Contains(subject, "D-28") {
					t.Error("the template comment reached the email")
				}
			})
		}
	}
}

func TestRenderPicksLocale(t *testing.T) {
	data := templateData{Link: "https://app.menuly.localhost/reset#token=CHANGE_ME"}
	if _, _, err := render(TemplatePasswordReset, "fr", data); err == nil {
		t.Error("an unknown locale rendered")
	}
	if _, _, err := render("welcome", "en", data); err == nil {
		t.Error("an unknown template rendered")
	}
}

// An invitation is sent before the user picks a language: English, then
// Kannada (D-28).
func TestInvitationIsBilingual(t *testing.T) {
	data := templateData{Link: "https://app.menuly.localhost/invite#token=CHANGE_ME"}
	m, err := compose(TemplateInvitation, "kn", "owner@example.test", data)
	if err != nil {
		t.Fatal(err)
	}
	_, en, _ := render(TemplateInvitation, "en", data)
	_, kn, _ := render(TemplateInvitation, "kn", data)
	if !strings.HasPrefix(m.Text, en) || !strings.HasSuffix(m.Text, kn) || strings.Count(m.Text, data.Link) != 2 {
		t.Fatalf("invitation text %q", m.Text)
	}
	r, err := compose(TemplatePasswordReset, "kn", "owner@example.test", data)
	if err != nil {
		t.Fatal(err)
	}
	if _, kn, _ := render(TemplatePasswordReset, "kn", data); r.Text != kn {
		t.Fatalf("reset text in kn: %q", r.Text)
	}
}
