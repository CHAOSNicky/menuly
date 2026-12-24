package notify

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// emailScripts are a letter range of each language that is not English.
var emailScripts = map[string]*regexp.Regexp{
	"kn": regexp.MustCompile(`\p{Kannada}`),
	"hi": regexp.MustCompile(`\p{Devanagari}`),
	"ta": regexp.MustCompile(`\p{Tamil}`),
}

// A Kannada or Tamil word right after a value would need a suffix on it.
var wordAfterValue = regexp.MustCompile(`(Test Cafe|Test Lang|[0-9]) *[\p{Kannada}\p{Tamil}]`)

// Every email exists in the four languages (D-139): a subject and a body with
// the link once, written in the language's script, with nothing left unrendered.
// A reader whose language is unknown gets English.
func TestEveryTemplateInFourLanguages(t *testing.T) {
	const link = "https://app.menuly.localhost/x#token=CHANGE_ME"
	names := []string{TemplateInvitation, TemplatePasswordReset, TemplateChangesRequested, TemplateTranslationChangesRequested,
		TemplateMenuApproval, TemplateMenuSentBack, TemplateTeamChanges}
	for _, name := range names {
		seen := map[string]bool{}
		for _, locale := range []string{"en", "kn", "hi", "ta"} {
			data := newTemplateData(link)
			data.RestaurantName, data.Count, data.Language, data.More = "Test Cafe", 2, "Test Lang", 3
			data.Changes = []changeLine{{Name: "Masala Dosa", Kind: "price"}}
			subject, body, err := render(name+"."+locale, data)
			if err != nil {
				t.Fatalf("%s %s: %v", name, locale, err)
			}
			if strings.Count(body, link) != 1 || strings.ContainsAny(subject+body, "{}") || strings.Contains(subject+body, "<no value>") {
				t.Errorf("%s %s: %q %q", name, locale, subject, body)
			}
			if script := emailScripts[locale]; script != nil && (!script.MatchString(subject) || !script.MatchString(body)) {
				t.Errorf("%s %s: subject or body is not in its script: %q %q", name, locale, subject, body)
			}
			if got := wordAfterValue.FindString(subject + "\n" + body); got != "" {
				t.Errorf("%s %s: a word follows a value: %q", name, locale, got)
			}
			seen[body] = true
		}
		if len(seen) != 4 {
			t.Errorf("%s: %d different texts", name, len(seen))
		}
	}
	en, err := Compose(TemplatePasswordReset, "en", "owner@example.test", link)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Compose(TemplatePasswordReset, "fr", "owner@example.test", link); err != nil || got != en {
		t.Errorf("an unknown language got %+v, %v", got, err)
	}
}

// A count of one and of three reads correctly, with the language of the
// translations named in the reader's language.
func TestCountsInEveryLanguage(t *testing.T) {
	const link = "https://admin.menuly.localhost/x"
	want := map[string]map[int]string{
		"en": {1: "1 Hindi translation ", 3: "3 Hindi translations "},
		"kn": {1: "ಹಿಂದಿ", 3: "ಹಿಂದಿ"},
		"hi": {1: "हिन्दी", 3: "हिन्दी"},
		"ta": {1: "இந்தி", 3: "இந்தி"},
	}
	for locale, counts := range want {
		for count, text := range counts {
			m, err := composeReview(TemplateTranslationChangesRequested, locale, "a@example.test", link, "Test Cafe", "hi", count)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(m.Text, text) || !strings.Contains(m.Text, strconv.Itoa(count)) {
				t.Errorf("%s %d: want %q and the count in\n%s", locale, count, text, m.Text)
			}
		}
	}
}

func TestRenderUnknownTemplate(t *testing.T) {
	if _, _, err := render("welcome", templateData{Link: "https://app.menuly.localhost/reset#token=CHANGE_ME"}); err == nil {
		t.Error("an unknown template rendered")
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
