package menuimport

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/chaosnicky/menuly/services/api/internal/catalog"
)

// The flags of a row: why a person should look closely (D-137).
const (
	flagPriceMissing   = "price_missing"
	flagPriceUnclear   = "price_unclear"
	flagSeveralPrices  = "several_prices"
	flagPossibleDouble = "possible_double"
	flagCategoryUnsure = "category_unsure"
	flagIndicText      = "indic_text"
	flagNoEnglish      = "no_english"
)

// Price is one price read from a menu. A label is a standard one (LabelCode)
// or a text of the menu (Label), checked and translated like a name.
type Price struct {
	LabelCode   string `json:"label_code,omitempty"`
	Label       string `json:"-"`
	AmountPaise int64  `json:"amount_paise"`
}

var (
	foreignMoney = regexp.MustCompile(`(?i)[$€£]|\b(usd|eur|gbp|aed)\b`)
	amountText   = regexp.MustCompile(`\d+(?:,\d{2,3})*(?:\.\d{1,2})?`)
	// A number with a unit is part of a label: "6 pcs", "300 ml".
	unitAfter    = regexp.MustCompile(`(?i)^\s?(pcs?|pieces?|nos?|ml|ltr|litres?|gms?|g|kg|inch(es)?|")($|[^\p{L}])`)
	priceSplit   = regexp.MustCompile(`[/|;\n]|,\s`)
	nameLabelSet = regexp.MustCompile(`[(\[]([^()\[\]]*[/|,][^()\[\]]*)[)\]]`)
	nameSplit    = regexp.MustCompile(`[/|,]`)
)

// currencyWords are no part of a price's label.
var currencyWords = map[string]bool{"rs": true, "inr": true, "mrp": true, "₹": true, "रु": true, "रू": true, "ರೂ": true, "ரூ": true}

const labelTrim = " \t-–—:.=()[]{}*+₹"

// asciiDigits writes Kannada, Hindi and Tamil digits as 0 to 9.
func asciiDigits(s string) string {
	return strings.Map(func(r rune) rune {
		for _, zero := range []rune{'०', '೦', '௦'} {
			if r >= zero && r <= zero+9 {
				return '0' + r - zero
			}
		}
		return r
	}, s)
}

// onRequest says the menu gives no amount on purpose: "MRP", "As per size".
func onRequest(printed string) bool {
	s := strings.ToLower(strings.ReplaceAll(printed, ".", ""))
	if strings.ContainsFunc(asciiDigits(s), unicode.IsDigit) {
		return false
	}
	for _, words := range []string{"mrp", "as per", "market price", "seasonal price"} {
		if strings.Contains(s, words) {
			return true
		}
	}
	return false
}

// ParsePrices reads the prices printed for the dish called name. standard maps
// a label in any language, in lower case, to its code. It never guesses: an
// amount in another currency, an extra ("+30") or a price it cannot read is
// flagged.
func ParsePrices(name, printed string, standard map[string]string) ([]Price, []string) {
	s := strings.ReplaceAll(asciiDigits(strings.ToValidUTF8(printed, "")), "/-", " ")
	if strings.Trim(s, labelTrim) == "" {
		return nil, []string{flagPriceMissing}
	}
	if foreignMoney.MatchString(s) || onRequest(s) {
		return nil, []string{flagPriceUnclear}
	}
	var prices []Price
	unclear := false
	for _, segment := range priceSplit.Split(s, -1) {
		if strings.Contains(segment, "+") {
			unclear = true // an extra, not a price of the dish
			continue
		}
		var found [][]int
		for _, m := range amountText.FindAllStringIndex(segment, -1) {
			if !unitAfter.MatchString(segment[m[1]:]) {
				found = append(found, m)
			}
		}
		end := 0
		for _, m := range found {
			label := cleanLabel(segment[end:m[0]])
			end = m[1]
			if label == "" && len(found) == 1 {
				label = cleanLabel(segment[m[1]:]) // "150 Half"
			}
			amount, ok := paise(segment[m[0]:m[1]])
			if !ok {
				unclear = true
				continue
			}
			p := Price{Label: label, AmountPaise: amount}
			if code, ok := standard[strings.ToLower(label)]; ok {
				p.LabelCode, p.Label = code, ""
			}
			prices = append(prices, p)
		}
	}
	labelFromName(name, prices, standard)
	var flags []string
	if len(prices) > catalog.MaxPriceEntries {
		prices, unclear = prices[:catalog.MaxPriceEntries], true
	}
	if len(prices) > 1 {
		flags = append(flags, flagSeveralPrices)
		for _, p := range prices {
			unclear = unclear || (p.Label == "" && p.LabelCode == "")
		}
	}
	if unclear || len(prices) == 0 {
		flags = append(flags, flagPriceUnclear)
	}
	return prices, flags
}

func cleanLabel(s string) string {
	var words []string
	for _, w := range strings.Fields(s) {
		if !currencyWords[strings.ToLower(strings.Trim(w, labelTrim))] && strings.Trim(w, labelTrim) != "" {
			words = append(words, w)
		}
	}
	return strings.Trim(strings.Join(words, " "), labelTrim)
}

// paise reads "1,200.50"; false for nothing, too much or no amount at all.
func paise(s string) (int64, bool) {
	whole, part, _ := strings.Cut(strings.ReplaceAll(s, ",", ""), ".")
	if len(whole) > 9 {
		return 0, false
	}
	rupees, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, false
	}
	amount := rupees * 100
	if part != "" {
		p, err := strconv.ParseInt((part + "0")[:2], 10, 64)
		if err != nil {
			return 0, false
		}
		amount += p
	}
	return amount, amount > 0 && amount <= catalog.MaxAmountPaise
}

// labelFromName takes the labels from the dish name, "Roti (Plain / Butter)",
// when none is printed at the prices and their number is the same.
func labelFromName(name string, prices []Price, standard map[string]string) {
	if len(prices) < 2 {
		return
	}
	for _, p := range prices {
		if p.Label != "" || p.LabelCode != "" {
			return
		}
	}
	m := nameLabelSet.FindStringSubmatch(name)
	if m == nil {
		return
	}
	parts := nameSplit.Split(m[1], -1)
	if len(parts) != len(prices) {
		return
	}
	for i := range prices {
		label := strings.TrimSpace(parts[i])
		if code, ok := standard[strings.ToLower(label)]; ok {
			prices[i].LabelCode = code
		} else {
			prices[i].Label = label
		}
	}
}
