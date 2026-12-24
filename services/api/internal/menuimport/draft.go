package menuimport

// From what was read on one page to the rows a person checks.

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	kindCategory = "category"
	kindItem     = "item"
	modeListed   = "listed"
	modeOnReq    = "on_request"
	// doubtful is the confidence below which a person looks closely.
	doubtful = 0.8
)

// draftText is one text of a row as it was printed.
type draftText struct {
	field      string // name, description or price_label
	position   int    // of the price a label belongs to
	locale     string
	text       string
	confidence float64
	box        *[4]float64
}

type draftRow struct {
	kind            string
	texts           []draftText
	flags           []string
	priceMode       string
	prices          []Price
	pricePrinted    string
	priceConfidence float64
	priceBox        *[4]float64
}

func (r draftRow) has(flag string) bool { return slices.Contains(r.flags, flag) }

func (r *draftRow) flag(flag string) {
	if !r.has(flag) {
		r.flags = append(r.flags, flag)
	}
}

// names returns the names of a row, in every language it is printed in.
func (r draftRow) names() []draftText {
	var out []draftText
	for _, t := range r.texts {
		if t.field == "name" {
			out = append(out, t)
		}
	}
	return out
}

type draftCategory struct {
	row   draftRow
	items []draftRow
	// continues: the page begins with dishes without a heading, so they
	// belong to the last section of the page before. row is then only used
	// when there is no such section.
	continues bool
}

var (
	hours = regexp.MustCompile(`(?i)[(\[]?\s*(\d{1,2}([:.]\d{2})?(\s*[ap]\.?m\.?)?\s*(-|–|—|to)\s*\d{1,2}([:.]\d{2})?\s*[ap]\.?m\.?` +
		`|\d{1,2}:\d{2}\s*(-|–|—|to)\s*\d{1,2}:\d{2})\s*[)\]]?` +
		// Times with words of any language between them: a bracket holding two clock times.
		`|[(\[][^()\[\]]*\d{1,2}:\d{2}[^()\[\]]*\d{1,2}:\d{2}[^()\[\]]*[)\]]`)
	taxNote    = regexp.MustCompile(`(?i)\b(gst|tax|taxes|service charge)\b`)
	extraStart = regexp.MustCompile(`(?i)^\s*(\+|add\b|extra\b)`)
	// An add-on in brackets after a price: "(Add chicken +60)".
	priceExtra = regexp.MustCompile(`(?i)\s*\(\s*((\+|add\b|extra\b)[^()]*)\)`)
	// A description that is one short bracket is a note printed with the name.
	nameNote = regexp.MustCompile(`^\([^()]{1,38}\)$`)
)

var locales = []string{"en", "kn", "hi", "ta"}

func texts(field string, byLocale map[string]Field) []draftText {
	var out []draftText
	for _, locale := range locales {
		if f, ok := byLocale[locale]; ok && f.Text != "" {
			out = append(out, draftText{field: field, locale: locale, text: f.Text, confidence: f.Confidence, box: f.Box})
		}
	}
	return out
}

// languageFlags marks what the names' languages ask of a person.
func (r *draftRow) languageFlags() {
	english := false
	for _, t := range r.names() {
		if t.locale == "en" {
			english = true
		} else {
			r.flag(flagIndicText)
		}
	}
	if !english {
		r.flag(flagNoEnglish)
	}
}

// draftPage turns one page into sections with their dishes. Headings without
// dishes, tax notes and extras are no dishes.
func draftPage(res PageResult, standard map[string]string) []draftCategory {
	var out []draftCategory
	for i, c := range res.Categories {
		category := draftCategory{row: draftRow{kind: kindCategory}}
		for _, t := range texts("name", c.Names) {
			// Serving hours are not part of a section's name.
			if t.text = strings.Trim(hours.ReplaceAllString(t.text, ""), " -–—|:,"); t.text != "" {
				category.row.texts = append(category.row.texts, t)
			}
		}
		names := category.row.names()
		category.continues = i == 0 && len(names) == 0
		category.row.languageFlags()
		if len(names) == 0 || slices.ContainsFunc(names, func(t draftText) bool { return t.box == nil || t.confidence < doubtful }) {
			category.row.flag(flagCategoryUnsure)
		}
		for _, it := range c.Items {
			category.add(it, standard)
		}
		// A heading without dishes is the page's title or slogan, unless it
		// stands last: its dishes may follow on the next page.
		if len(category.items) == 0 && (i != len(res.Categories)-1 || len(names) == 0) {
			continue
		}
		out = append(out, category)
	}
	return out
}

func (c *draftCategory) add(it PageItem, standard map[string]string) {
	row := draftRow{kind: kindItem, priceMode: modeListed,
		texts:        append(texts("name", it.Names), texts("description", it.Descriptions)...),
		pricePrinted: it.Prices.Text, priceConfidence: it.Prices.Confidence, priceBox: it.Prices.Box}
	row.keepNotes()
	names := row.names()
	if len(names) == 0 {
		return
	}
	name := names[0].text // English when printed
	var extras []string
	for _, m := range priceExtra.FindAllStringSubmatch(it.Prices.Text, -1) {
		extras = append(extras, strings.TrimSpace(m[1]))
	}
	it.Prices.Text = strings.TrimSpace(priceExtra.ReplaceAllString(it.Prices.Text, ""))
	row.pricePrinted = it.Prices.Text
	if extraStart.MatchString(name) && strings.Contains(name+it.Prices.Text, "+") && len(c.items) > 0 {
		c.items[len(c.items)-1].addExtra(names[0].locale, strings.TrimSpace(name+" "+it.Prices.Text))
		return
	}
	prices, flags := ParsePrices(name, it.Prices.Text, standard)
	if len(prices) == 0 && slices.ContainsFunc(names, func(t draftText) bool { return taxNote.MatchString(t.text) }) {
		return
	}
	row.prices = prices
	for _, f := range flags {
		row.flag(f)
	}
	if onRequest(it.Prices.Text) {
		row.priceMode = modeOnReq
	}
	for i, p := range prices {
		if p.Label != "" {
			row.texts = append(row.texts, draftText{field: "price_label", position: i, locale: script(p.Label), text: p.Label,
				confidence: it.Prices.Confidence, box: it.Prices.Box})
		}
	}
	for _, extra := range extras {
		row.addExtra(names[0].locale, extra)
	}
	row.languageFlags()
	c.items = append(c.items, row)
}

// keepNotes puts a note such as "(2 pieces)" back into the name of its
// language; only longer text that describes the dish stays a description.
func (r *draftRow) keepNotes() {
	r.texts = slices.DeleteFunc(r.texts, func(note draftText) bool {
		if note.field != "description" || !nameNote.MatchString(note.text) {
			return false
		}
		i := slices.IndexFunc(r.texts, func(t draftText) bool { return t.field == "name" && t.locale == note.locale })
		if i < 0 {
			return false
		}
		if !strings.Contains(r.texts[i].text, note.text) {
			r.texts[i].text += " " + note.text
		}
		return true
	})
}

// addExtra keeps an extra in the description of the dish above it.
func (r *draftRow) addExtra(locale, extra string) {
	r.flag(flagPriceUnclear)
	for i, t := range r.texts {
		if t.field == "description" && t.locale == locale {
			r.texts[i].text = strings.TrimRight(t.text, ". ") + ". " + extra
			return
		}
	}
	r.texts = append(r.texts, draftText{field: "description", locale: locale, text: extra})
}

// script guesses the language of a label from its letters.
func script(s string) string {
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Kannada, r):
			return "kn"
		case unicode.Is(unicode.Devanagari, r):
			return "hi"
		case unicode.Is(unicode.Tamil, r):
			return "ta"
		}
	}
	return "en"
}
