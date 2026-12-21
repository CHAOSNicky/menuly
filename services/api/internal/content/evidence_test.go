package content

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidateEvidence(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	submitted := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	agreedBy := uuid.MustParse("00000000-0000-4000-8000-0000000000aa")
	ok := func(mutate func(e *Evidence)) Evidence {
		e := Evidence{Method: "whatsapp", AgreedBy: agreedBy, AgreedAt: now.Add(-time.Hour), Note: "Owner agreed in the group chat."}
		if mutate != nil {
			mutate(&e)
		}
		return e
	}
	cases := []struct {
		name      string
		e         Evidence
		notBefore *time.Time
		want      map[string]string // nil = valid
	}{
		{name: "whatsapp", e: ok(nil), notBefore: &submitted},
		{name: "phone", e: ok(func(e *Evidence) { e.Method = "phone" }), notBefore: &submitted},
		{name: "in person", e: ok(func(e *Evidence) { e.Method = "in_person" }), notBefore: &submitted},
		{name: "email", e: ok(func(e *Evidence) { e.Method = "email" }), notBefore: &submitted},
		{name: "method unknown", e: ok(func(e *Evidence) { e.Method = "sms" }), notBefore: &submitted, want: map[string]string{"method": "method_invalid"}},
		{name: "method empty", e: ok(func(e *Evidence) { e.Method = "" }), notBefore: &submitted, want: map[string]string{"method": "method_invalid"}},
		{name: "method in capitals", e: ok(func(e *Evidence) { e.Method = "WhatsApp" }), notBefore: &submitted, want: map[string]string{"method": "method_invalid"}},
		{name: "agreed now", e: ok(func(e *Evidence) { e.AgreedAt = now }), notBefore: &submitted},
		{name: "agreed in the future", e: ok(func(e *Evidence) { e.AgreedAt = now.Add(time.Nanosecond) }), notBefore: &submitted, want: map[string]string{"agreed_at": "agreed_at_invalid"}},
		{name: "agreed at the submission time", e: ok(func(e *Evidence) { e.AgreedAt = submitted }), notBefore: &submitted},
		{name: "agreed before the submission", e: ok(func(e *Evidence) { e.AgreedAt = submitted.Add(-time.Nanosecond) }), notBefore: &submitted, want: map[string]string{"agreed_at": "agreed_at_invalid"}},
		{name: "no lower bound with nil", e: ok(func(e *Evidence) { e.AgreedAt = now.AddDate(-5, 0, 0) }), notBefore: nil},
		{name: "future still refused with nil", e: ok(func(e *Evidence) { e.AgreedAt = now.Add(time.Minute) }), notBefore: nil, want: map[string]string{"agreed_at": "agreed_at_invalid"}},
		{name: "agreed_at not set", e: ok(func(e *Evidence) { e.AgreedAt = time.Time{} }), notBefore: nil, want: map[string]string{"agreed_at": "agreed_at_invalid"}},
		{name: "note empty", e: ok(func(e *Evidence) { e.Note = "" }), notBefore: &submitted, want: map[string]string{"note": "note_invalid"}},
		{name: "note blank", e: ok(func(e *Evidence) { e.Note = " \t " }), notBefore: &submitted, want: map[string]string{"note": "note_invalid"}},
		{name: "note of 2000 characters", e: ok(func(e *Evidence) { e.Note = strings.Repeat("ಅ", 2000) }), notBefore: &submitted},
		{name: "note of 2001 characters", e: ok(func(e *Evidence) { e.Note = strings.Repeat("a", 2001) }), notBefore: &submitted, want: map[string]string{"note": "note_invalid"}},
		{name: "line break in the note", e: ok(func(e *Evidence) { e.Note = "a\nb" }), notBefore: &submitted, want: map[string]string{"note": "note_invalid"}},
		{name: "NUL in the note", e: ok(func(e *Evidence) { e.Note = "a\x00b" }), notBefore: &submitted, want: map[string]string{"note": "note_invalid"}},
		{name: "invalid UTF-8 in the note", e: ok(func(e *Evidence) { e.Note = "a\xff" }), notBefore: &submitted, want: map[string]string{"note": "note_invalid"}},
		{name: "right-to-left override in the note", e: ok(func(e *Evidence) { e.Note = "a\u202Eb" }), notBefore: &submitted, want: map[string]string{"note": "note_invalid"}},
		{name: "several errors", e: ok(func(e *Evidence) { e.Method, e.Note = "x", "" }), notBefore: &submitted, want: map[string]string{"method": "method_invalid", "note": "note_invalid"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ValidateEvidence(c.e, c.notBefore, now)
			f := fields(t, err)
			if c.want == nil {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				if got.Note != strings.TrimSpace(c.e.Note) || got.Method != c.e.Method || got.AgreedBy != agreedBy || !got.AgreedAt.Equal(c.e.AgreedAt) {
					t.Errorf("evidence changed: %+v", got)
				}
				return
			}
			if len(f) != len(c.want) {
				t.Fatalf("errors %v, want %v", f, c.want)
			}
			for k, v := range c.want {
				if f[k] != v {
					t.Errorf("errors %v, want %v", f, c.want)
				}
			}
		})
	}

	t.Run("the note is trimmed and the time is UTC", func(t *testing.T) {
		e := ok(func(e *Evidence) {
			e.Note = "  agreed  "
			e.AgreedAt = time.Date(2026, 12, 19, 10, 0, 0, 0, time.FixedZone("IST", 19800))
		})
		got, err := ValidateEvidence(e, &submitted, now)
		if err != nil {
			t.Fatal(err)
		}
		if got.Note != "agreed" || got.AgreedAt.Location() != time.UTC {
			t.Errorf("not normalized: %+v", got)
		}
	})
}

func TestValidateComment(t *testing.T) {
	cases := []struct {
		name, in, want, code string // want is the trimmed comment; code the error code ("" = valid)
	}{
		{name: "plain", in: "Please check the price.", want: "Please check the price."},
		{name: "trimmed", in: "  Fix the name \t", want: "Fix the name"},
		{name: "1000 characters", in: strings.Repeat("ಅ", 1000), want: strings.Repeat("ಅ", 1000)},
		{name: "empty", in: "", code: "comment_required"},
		{name: "blank", in: " \t ", code: "comment_required"},
		{name: "1001 characters", in: strings.Repeat("a", 1001), code: "comment_invalid"},
		{name: "line break", in: "a\nb", code: "comment_invalid"},
		{name: "NUL", in: "a\x00b", code: "comment_invalid"},
		{name: "invalid UTF-8", in: "a\xff", code: "comment_invalid"},
		{name: "bidi override", in: "a\u202Eb", code: "comment_invalid"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ValidateComment(c.in)
			if c.code == "" {
				if err != nil || got != c.want {
					t.Errorf("got %q, %v; want %q", got, err, c.want)
				}
				return
			}
			if f := fields(t, err); len(f) != 1 || f["comment"] != c.code {
				t.Errorf("errors %v, want comment: %s", f, c.code)
			}
		})
	}
}

func FuzzValidateEvidenceAndComment(f *testing.F) {
	f.Add("whatsapp", "Owner agreed.", int64(-3600))
	f.Add("", "a\nb", int64(10))
	f.Add("email", strings.Repeat("a", 2001), int64(-1e12))
	f.Add("phone", " \u202E ", int64(0))
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	notBefore := now.Add(-48 * time.Hour)
	f.Fuzz(func(t *testing.T, method, note string, offset int64) {
		e := Evidence{Method: method, Note: note, AgreedAt: now.Add(time.Duration(offset) * time.Second)}
		if got, err := ValidateEvidence(e, &notBefore, now); err == nil {
			n := len([]rune(got.Note))
			if n < 1 || n > 2000 || got.AgreedAt.After(now) || got.AgreedAt.Before(notBefore) || got.Note != strings.TrimSpace(got.Note) {
				t.Errorf("evidence passed: %+v", got)
			}
			if strings.ContainsFunc(got.Note, func(r rune) bool { return r < 0x20 || (r >= 0x7f && r < 0xa0) }) {
				t.Errorf("control character passed in %q", got.Note)
			}
		}
		if got, err := ValidateComment(note); err == nil {
			if n := len([]rune(got)); n < 1 || n > 1000 || got != strings.TrimSpace(got) {
				t.Errorf("comment passed: %q", got)
			}
		}
	})
}
