package catalog

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
)

// fields returns the field errors of a validation error, or nil.
func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.Validation || ae.Code != "validation" {
		t.Fatalf("error %v is not a validation error with code \"validation\"", err)
	}
	return ae.Fields
}

func TestValidatePrices(t *testing.T) {
	id1, id2 := uuid.New(), uuid.New()
	half := PriceEntry{LabelCode: "half", AmountPaise: 6000}
	full := PriceEntry{LabelCode: "full", AmountPaise: 10000}
	plain := PriceEntry{AmountPaise: 3000}
	six := []PriceEntry{{LabelCode: "half", AmountPaise: 1}, {LabelCode: "full", AmountPaise: 2}, {LabelCode: "regular", AmountPaise: 3},
		{LabelCode: "large", AmountPaise: 4}, {LabelCode: "plate", AmountPaise: 5}, {LabelCustom: "Family", AmountPaise: 6}}

	cases := []struct {
		name    string
		mode    string
		entries []PriceEntry
		want    map[string]string // nil = valid
	}{
		{name: "one unlabelled entry", mode: "listed", entries: []PriceEntry{plain}},
		{name: "one labelled entry", mode: "listed", entries: []PriceEntry{half}},
		{name: "two labelled entries", mode: "listed", entries: []PriceEntry{half, full}},
		{name: "standard and custom label", mode: "listed", entries: []PriceEntry{half, {LabelCustom: "Jumbo", AmountPaise: 15000}}},
		{name: "six entries", mode: "listed", entries: six},
		{name: "on request without entries", mode: "on_request"},
		{name: "amount at the typing guard", mode: "listed", entries: []PriceEntry{{AmountPaise: MaxAmountPaise}}},
		{name: "custom label of 30 Kannada characters", mode: "listed", entries: []PriceEntry{{LabelCustom: strings.Repeat("ಅ", 30), AmountPaise: 100}}},
		{name: "blank custom label counts as no label", mode: "listed", entries: []PriceEntry{{LabelCustom: "   ", AmountPaise: 100}}},

		{name: "mode empty", mode: "", entries: []PriceEntry{plain}, want: map[string]string{"price_mode": "price_mode_invalid"}},
		{name: "mode unknown", mode: "free", want: map[string]string{"price_mode": "price_mode_invalid"}},
		{name: "listed without entries", mode: "listed", want: map[string]string{"prices": "entries_count"}},
		{name: "seven entries", mode: "listed", entries: append(append([]PriceEntry{}, six...), PriceEntry{LabelCustom: "Party", AmountPaise: 7}), want: map[string]string{"prices": "entries_count"}},
		{name: "on request with an entry", mode: "on_request", entries: []PriceEntry{plain}, want: map[string]string{"prices": "entries_count"}},
		{name: "amount zero", mode: "listed", entries: []PriceEntry{{AmountPaise: 0}}, want: map[string]string{"prices[0].amount": "amount_invalid"}},
		{name: "amount negative", mode: "listed", entries: []PriceEntry{{AmountPaise: -1}}, want: map[string]string{"prices[0].amount": "amount_invalid"}},
		{name: "amount above the guard", mode: "listed", entries: []PriceEntry{{AmountPaise: MaxAmountPaise + 1}}, want: map[string]string{"prices[0].amount": "amount_invalid"}},
		{name: "two entries, second unlabelled", mode: "listed", entries: []PriceEntry{half, plain}, want: map[string]string{"prices[1].label": "label_required"}},
		{name: "two entries, both unlabelled", mode: "listed", entries: []PriceEntry{plain, plain}, want: map[string]string{"prices[0].label": "label_required", "prices[1].label": "label_required"}},
		{name: "code and custom together", mode: "listed", entries: []PriceEntry{{LabelCode: "half", LabelCustom: "Small", AmountPaise: 100}}, want: map[string]string{"prices[0].label": "label_both"}},
		{name: "unknown code", mode: "listed", entries: []PriceEntry{{LabelCode: "jumbo", AmountPaise: 100}}, want: map[string]string{"prices[0].label": "label_unknown"}},
		{name: "code in capitals", mode: "listed", entries: []PriceEntry{{LabelCode: "Half", AmountPaise: 100}}, want: map[string]string{"prices[0].label": "label_unknown"}},
		{name: "custom label of 31 characters", mode: "listed", entries: []PriceEntry{{LabelCustom: strings.Repeat("a", 31), AmountPaise: 100}}, want: map[string]string{"prices[0].label": "label_invalid"}},
		{name: "custom label with a line break", mode: "listed", entries: []PriceEntry{{LabelCustom: "a\nb", AmountPaise: 100}}, want: map[string]string{"prices[0].label": "label_invalid"}},
		{name: "custom label invalid UTF-8", mode: "listed", entries: []PriceEntry{{LabelCustom: "a\xff", AmountPaise: 100}}, want: map[string]string{"prices[0].label": "label_invalid"}},
		{name: "custom labels equal ignoring case", mode: "listed", entries: []PriceEntry{{LabelCustom: "Jumbo", AmountPaise: 1}, {LabelCustom: " jumbo ", AmountPaise: 2}}, want: map[string]string{"prices[1].label": "label_duplicate"}},
		{name: "custom label equals the standard text on the item", mode: "listed", entries: []PriceEntry{half, {LabelCustom: "HALF", AmountPaise: 2}}, want: map[string]string{"prices[1].label": "label_duplicate"}},
		{name: "standard label twice", mode: "listed", entries: []PriceEntry{half, {LabelCode: "half", AmountPaise: 2}}, want: map[string]string{"prices[1].label": "label_duplicate"}},
		{name: "several errors are all reported", mode: "listed", entries: []PriceEntry{{LabelCode: "half", AmountPaise: 0}, plain}, want: map[string]string{"prices[0].amount": "amount_invalid", "prices[1].label": "label_required"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ValidatePrices(c.mode, c.entries)
			f := fields(t, err)
			if c.want == nil {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				if len(got) != len(c.entries) {
					t.Fatalf("returned %d entries, want %d", len(got), len(c.entries))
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
			if got != nil {
				t.Errorf("returned entries %v with an error", got)
			}
		})
	}

	t.Run("entry IDs are kept and labels are trimmed", func(t *testing.T) {
		got, err := ValidatePrices("listed", []PriceEntry{
			{ID: &id1, LabelCode: "half", AmountPaise: 6000},
			{ID: &id2, LabelCustom: "  Jumbo  ", AmountPaise: 15000},
			{LabelCode: "full", AmountPaise: 10000},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got[0].ID == nil || *got[0].ID != id1 || got[1].ID == nil || *got[1].ID != id2 || got[2].ID != nil {
			t.Errorf("IDs not kept: %+v", got)
		}
		if got[1].LabelCustom != "Jumbo" {
			t.Errorf("custom label %q, want trimmed", got[1].LabelCustom)
		}
	})

	t.Run("the input is not modified", func(t *testing.T) {
		in := []PriceEntry{{LabelCustom: " a ", AmountPaise: 1}, {LabelCode: "full", AmountPaise: 2}}
		if _, err := ValidatePrices("listed", in); err != nil {
			t.Fatal(err)
		}
		if in[0].LabelCustom != " a " {
			t.Errorf("the caller's slice changed: %+v", in)
		}
	})
}

func TestPriceLabelCodes(t *testing.T) {
	want := []string{"half", "full", "regular", "large", "plate", "single", "double"}
	if len(PriceLabelCodes) != len(want) {
		t.Fatalf("PriceLabelCodes = %v, want %v", PriceLabelCodes, want)
	}
	for i, c := range want {
		if PriceLabelCodes[i] != c {
			t.Errorf("PriceLabelCodes[%d] = %q, want %q", i, PriceLabelCodes[i], c)
		}
	}
}

func TestValidateCategoryName(t *testing.T) {
	cases := []struct {
		name, in, want, code string
	}{
		{name: "plain", in: "Breakfast", want: "Breakfast"},
		{name: "trimmed", in: "  Beverages ", want: "Beverages"},
		{name: "80 Kannada characters", in: strings.Repeat("ಅ", 80), want: strings.Repeat("ಅ", 80)},
		{name: "empty", in: "", code: "name_required"},
		{name: "blank", in: " \t ", code: "name_required"},
		{name: "81 characters", in: strings.Repeat("a", 81), code: "too_long"},
		{name: "line break", in: "a\nb", code: "control_character"},
		{name: "invalid UTF-8", in: "a\xff", code: "control_character"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ValidateCategoryName(c.in)
			if c.code == "" {
				if err != nil || got != c.want {
					t.Fatalf("got %q, %v; want %q", got, err, c.want)
				}
				return
			}
			if f := fields(t, err); f["name"] != c.code || len(f) != 1 {
				t.Fatalf("errors %v, want name: %s", f, c.code)
			}
		})
	}
}

func FuzzValidatePrices(f *testing.F) {
	f.Add("listed", "half", "", int64(6000), "", "Jumbo", int64(100))
	f.Add("listed", "", "", int64(0), "", "", int64(-1))
	f.Add("on_request", "", "x", int64(5), "", "", int64(0))
	f.Add("listed", "half", "half", int64(MaxAmountPaise+1), "a\xff", "\n", int64(1))
	f.Add("", "full", strings.Repeat("ಅ", 40), int64(1), "FULL", " jumbo ", int64(2))
	f.Fuzz(func(t *testing.T, mode, code1, custom1 string, amount1 int64, code2, custom2 string, amount2 int64) {
		in := []PriceEntry{{LabelCode: code1, LabelCustom: custom1, AmountPaise: amount1}, {LabelCode: code2, LabelCustom: custom2, AmountPaise: amount2}}
		got, err := ValidatePrices(mode, in)
		if err != nil {
			if got != nil {
				t.Error("entries returned with an error")
			}
			return
		}
		// What passes fits the database: counts, amounts, labels.
		switch mode {
		case "listed":
			if len(got) < 1 || len(got) > 6 {
				t.Fatalf("listed with %d entries passed", len(got))
			}
		case "on_request":
			if len(got) != 0 {
				t.Fatalf("on_request with %d entries passed", len(got))
			}
		default:
			t.Fatalf("mode %q passed", mode)
		}
		for _, e := range got {
			if e.AmountPaise <= 0 || e.AmountPaise > MaxAmountPaise {
				t.Errorf("amount %d passed", e.AmountPaise)
			}
			if e.LabelCode != "" && e.LabelCustom != "" {
				t.Errorf("both labels passed: %+v", e)
			}
			if len(got) >= 2 && e.LabelCode == "" && e.LabelCustom == "" {
				t.Errorf("unlabelled entry among %d passed", len(got))
			}
			if e.LabelCustom != strings.TrimSpace(e.LabelCustom) {
				t.Errorf("custom label %q not trimmed", e.LabelCustom)
			}
		}
		// Validating what passed changes nothing.
		again, err := ValidatePrices(mode, got)
		if err != nil || len(again) != len(got) {
			t.Fatalf("revalidating: %v, %d entries, want %d", err, len(again), len(got))
		}
		for i := range got {
			if again[i] != got[i] && (again[i].ID != got[i].ID || again[i].LabelCode != got[i].LabelCode || again[i].LabelCustom != got[i].LabelCustom || again[i].AmountPaise != got[i].AmountPaise) {
				t.Errorf("entry %d changed on revalidation: %+v → %+v", i, got[i], again[i])
			}
		}
	})
}
