package notify

import (
	"strings"
	"testing"
)

// The three emails of this release exist in the four languages (D-139), each in
// its own script, with the link and the restaurant's name.
func TestNewTemplatesInFourLanguages(t *testing.T) {
	const link = "https://app.menuly.localhost/r/x"
	scripts := map[string][2]rune{"en": {'a', 'z'}, "kn": {0x0C80, 0x0CFF}, "hi": {0x0900, 0x097F}, "ta": {0x0B80, 0x0BFF}}
	var lines []changeLine
	for _, kind := range []string{"text", "price", "availability", "structure", "visibility", "settings", "translation", "languages", "dietary", "photo", "branding", "restored", "contacts"} {
		lines = append(lines, changeLine{Name: "Idli", Kind: kind}, changeLine{Kind: kind})
	}
	for _, name := range []string{TemplateMenuApproval, TemplateMenuSentBack, TemplateTeamChanges} {
		for locale, script := range scripts {
			t.Run(name+"."+locale, func(t *testing.T) {
				data := newTemplateData(link)
				data.RestaurantName, data.Changes, data.More = "Bistro A", lines, 3
				subject, body, err := render(name+"."+locale, data)
				if err != nil {
					t.Fatal(err)
				}
				own := func(r rune) bool { return r >= script[0] && r <= script[1] }
				if !strings.ContainsFunc(subject, own) || !strings.ContainsFunc(body, own) {
					t.Errorf("not in the script of %s:\n%s\n%s", locale, subject, body)
				}
				if !strings.Contains(subject, "Bistro A") || !strings.Contains(body, link) {
					t.Errorf("no name or link:\n%s\n%s", subject, body)
				}
				if name == TemplateTeamChanges {
					if n := strings.Count(body, "\n- "); n != len(lines) {
						t.Errorf("%d lines for %d changes:\n%s", n, len(lines), body)
					}
					for _, l := range strings.Split(body, "\n") {
						if strings.HasPrefix(l, "- ") && !strings.ContainsFunc(l, own) {
							t.Errorf("a line with no words: %q", l)
						}
					}
				}
				if strings.ContainsAny(subject+body, "{}") {
					t.Errorf("an unparsed action:\n%s", body)
				}
			})
		}
	}
}
