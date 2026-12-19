// Package catalog owns a restaurant's menu: categories, items, price entries
// and the fast-update fields (doc 03 §5). This file holds the pure rules.
package catalog

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
)

// Limits of the price rules (D-14, D-43 [C]). The database holds the same
// counts in a deferred trigger and the same label limits in check constraints
// (migration 00009).
const (
	MaxPriceEntries   = 6
	MaxLabelChars     = 30
	MaxCategoryChars  = 80
	MaxAmountPaise    = 100_000_000 // ₹10,00,000: a typing guard, not a business rule
	priceModeListed   = "listed"
	priceModeOnReq    = "on_request"
	codeValidation    = "validation"
	codeLabelRequired = "label_required"
)

// PriceLabelCodes are the standard price labels (vocabulary price_label, D-43),
// in display order.
var PriceLabelCodes = []string{"half", "full", "regular", "large", "plate", "single", "double"}

// PriceLabelEnglish is the English text of each standard label, the text a
// custom label is compared with.
var PriceLabelEnglish = map[string]string{
	"half": "Half", "full": "Full", "regular": "Regular", "large": "Large", "plate": "Plate", "single": "Single", "double": "Double",
}

// PriceEntry is one price of an item, display-only (D-14). ID is nil for an
// entry that does not exist yet; a kept entry carries its ID so edits and
// reorders never change it (offers key on it, doc 05 §3.3).
type PriceEntry struct {
	ID          *uuid.UUID
	LabelCode   string // a standard label, or empty
	LabelCustom string // a restaurant-defined label, or empty
	AmountPaise int64
}

// ValidatePrices checks a price mode and its entries and returns the entries
// normalized (custom labels trimmed). On failure it returns a validation
// error whose fields are "price_mode", "prices" (the count) and
// "prices[i].amount" or "prices[i].label" (T7 plan, Global Constraints).
func ValidatePrices(mode string, entries []PriceEntry) ([]PriceEntry, error) {
	errs := map[string]string{}
	switch mode {
	case priceModeListed:
		if n := len(entries); n < 1 || n > MaxPriceEntries {
			errs["prices"] = "entries_count"
		}
	case priceModeOnReq:
		if len(entries) != 0 {
			errs["prices"] = "entries_count"
		}
	default:
		errs["price_mode"] = "price_mode_invalid"
	}
	if len(errs) != 0 {
		return nil, apperr.Invalid(codeValidation, errs)
	}

	out := make([]PriceEntry, len(entries))
	seen := map[string]bool{}
	for i, e := range entries {
		e.LabelCustom = strings.TrimSpace(e.LabelCustom)
		out[i] = e
		if e.AmountPaise <= 0 || e.AmountPaise > MaxAmountPaise {
			errs[fmt.Sprintf("prices[%d].amount", i)] = "amount_invalid"
		}
		if code := labelProblem(e, len(entries) >= 2); code != "" {
			errs[fmt.Sprintf("prices[%d].label", i)] = code
			continue
		}
		key := ""
		switch {
		case e.LabelCode != "":
			key = strings.ToLower(PriceLabelEnglish[e.LabelCode])
		case e.LabelCustom != "":
			key = strings.ToLower(e.LabelCustom)
		}
		if key == "" {
			continue
		}
		if seen[key] {
			errs[fmt.Sprintf("prices[%d].label", i)] = "label_duplicate"
		}
		seen[key] = true
	}
	if len(errs) != 0 {
		return nil, apperr.Invalid(codeValidation, errs)
	}
	return out, nil
}

// labelProblem returns the error code of an entry's label, or "". With two or
// more entries every entry needs a label (D-43 [C]).
func labelProblem(e PriceEntry, needLabel bool) string {
	switch {
	case e.LabelCode != "" && e.LabelCustom != "":
		return "label_both"
	case e.LabelCode != "":
		for _, c := range PriceLabelCodes {
			if c == e.LabelCode {
				return ""
			}
		}
		return "label_unknown"
	case e.LabelCustom != "":
		if !plaintext.Valid(e.LabelCustom, MaxLabelChars) {
			return "label_invalid"
		}
		return ""
	case needLabel:
		return codeLabelRequired
	}
	return ""
}

// ValidateCategoryName trims a category name and checks it: 1 to 80
// characters, no control characters. Failures are fields {"name": code}.
func ValidateCategoryName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", apperr.Invalid(codeValidation, map[string]string{"name": "name_required"})
	case !plaintext.Valid(name, math.MaxInt):
		return "", apperr.Invalid(codeValidation, map[string]string{"name": "control_character"})
	case utf8.RuneCountInString(name) > MaxCategoryChars:
		return "", apperr.Invalid(codeValidation, map[string]string{"name": "too_long"})
	}
	return name, nil
}
