package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/billing"
)

// Every notice to the Owner exists in the four languages (D-139): a subject and
// a body of its own with the restaurant and the link, its date as the language
// writes it, and no price or plan name (D-39, D-138).
func TestOwnerNoticeInFourLanguages(t *testing.T) {
	const link = "https://app.menuly.localhost/r/x"
	named := time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC)
	dates := map[string]string{"en": "1 February 2027", "kn": "ಫೆಬ್ರವರಿ 1, 2027", "hi": "1 फ़रवरी 2027", "ta": "1 பிப்ரவரி, 2027"}
	// Whether the email of each kind names a date, as owner_notices.kind lists them.
	kinds := map[string]bool{"trial_7": true, "trial_3": true, "trial_1": true, "trial_paused": true, "grace_started": true,
		"grace_last": true, "lapse_paused": true, "access_7": true, "menuly_paused": false, "menuly_resumed": false}
	// While Menuly's pause is on, the reminders of a coming end read differently.
	own := map[string]bool{"trial_7": true, "trial_3": true, "trial_1": true, "grace_started": true, "grace_last": true}
	for locale, date := range dates {
		seen := map[string]bool{}
		for kind, dated := range kinds {
			for _, menuly := range []bool{false, true} {
				m, err := composeOwnerNotice(locale, "owner@example.test", link, "Test Cafe", kind,
					billing.NoticeEmail{Date: named, PausedByMenuly: menuly && own[kind]})
				if err != nil {
					t.Fatalf("%s %s: %v", kind, locale, err)
				}
				all := m.Subject + "\n" + m.Text
				if strings.ContainsAny(all, "{}₹") || strings.Contains(all, "<no value>") || strings.Count(m.Text, link) != 1 ||
					!strings.Contains(m.Text, "Test Cafe") {
					t.Errorf("%s %s: %q %q", kind, locale, m.Subject, m.Text)
				}
				if n := strings.Count(all, date); (n > 0) != dated {
					t.Errorf("%s %s: the date stands %d times:\n%s", kind, locale, n, all)
				}
				if script := emailScripts[locale]; script != nil && (!script.MatchString(m.Subject) || !script.MatchString(m.Text)) {
					t.Errorf("%s %s: not in its script: %q %q", kind, locale, m.Subject, m.Text)
				}
				// No case ending would be needed on a date or a name.
				if got := wordAfterValue.FindString(strings.ReplaceAll(all, date, "DATE")); got != "" {
					t.Errorf("%s %s: a word follows a value: %q", kind, locale, got)
				}
				seen[m.Subject+m.Text] = true
			}
		}
		// The three reminders of a trial's end read the same, in both of their
		// texts; the two of the extra days have two texts each.
		if want := len(kinds) - 2 + 3; len(seen) != want {
			t.Errorf("%s: %d different emails, want %d", locale, len(seen), want)
		}
	}
}

// Each month is written in every language.
func TestEmailDateMonths(t *testing.T) {
	for _, locale := range emailLocales {
		seen := map[string]bool{}
		for month := time.January; month <= time.December; month++ {
			seen[emailDate(locale, time.Date(2027, month, 9, 0, 0, 0, 0, time.UTC))] = true
		}
		if len(seen) != 12 {
			t.Errorf("%s: %d different months", locale, len(seen))
		}
	}
}
