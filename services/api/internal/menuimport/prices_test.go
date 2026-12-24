package menuimport

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// labels is the standard vocabulary as the job loads it, with one Kannada,
// Hindi and Tamil word each.
var labels = map[string]string{"half": "half", "full": "full", "regular": "regular", "large": "large",
	"plate": "plate", "single": "single", "double": "double", "ಅರ್ಧ": "half", "ಪೂರ್ಣ": "full", "आधा": "half", "முழு": "full"}

// show writes prices as "half=15000 Butter=3500".
func show(prices []Price) string {
	out := make([]string, len(prices))
	for i, p := range prices {
		out[i] = fmt.Sprintf("%s%s=%d", p.LabelCode, p.Label, p.AmountPaise)
	}
	return strings.Join(out, " ")
}

func TestParsePrices(t *testing.T) {
	const unclear, several, missing = "price_unclear", "several_prices", "price_missing"
	for _, c := range []struct {
		name, printed, want string
		flags               []string
	}{
		{"Idli", "80", "=8000", nil},
		{"Idli", "₹80/-", "=8000", nil},
		{"Idli", "Rs. 80.50", "=8050", nil},
		{"Idli", "INR 80.5", "=8050", nil},
		{"Idli", "₹ 1,200", "=120000", nil},
		{"Idli", "೮೦", "=8000", nil},
		{"Idli", "८०/-", "=8000", nil},
		{"Paneer", "Half 150 / Full 260", "half=15000 full=26000", []string{several}},
		{"Paneer", "Half - ₹150, Full - ₹260", "half=15000 full=26000", []string{several}},
		{"Paneer", "Half 150 Full 260", "half=15000 full=26000", []string{several}},
		{"Paneer", "150 Half | 260 Full", "half=15000 full=26000", []string{several}},
		{"Paneer", "ಅರ್ಧ 150 / ಪೂರ್ಣ 260", "half=15000 full=26000", []string{several}},
		{"Paneer", "150/260", "=15000 =26000", []string{unclear, several}},
		{"Momos", "6 pcs 120 / 12 pcs 220", "6 pcs=12000 12 pcs=22000", []string{several}},
		{"Lassi", "300 ml: 60", "300 ml=6000", nil},
		{"Tandoori Roti (Plain / Butter)", "₹30 / ₹35", "Plain=3000 Butter=3500", []string{several}},
		{"Fish of the day", "MRP", "", []string{unclear}},
		{"Crab", "As per size", "", []string{unclear}},
		{"Pizza", "$6.50", "", []string{unclear}},
		{"Burger", "+3.00", "", []string{unclear}},
		{"Burger", "120 / Cheese +30", "=12000", []string{unclear}},
		{"Water", "0", "", []string{unclear}},
		{"Water", "99999999", "", []string{unclear}},
		{"Water", "ask us", "", []string{unclear}},
		{"Water", "", "", []string{missing}},
		{"Water", " - ", "", []string{missing}},
		{"Set", "10/20/30/40/50/60/70", "=1000 =2000 =3000 =4000 =5000 =6000", []string{unclear, several}},
	} {
		got, flags := ParsePrices(c.name, c.printed, labels)
		slices.Sort(flags)
		slices.Sort(c.flags)
		if show(got) != c.want || !slices.Equal(flags, c.flags) {
			t.Errorf("%q %q: %q %v, want %q %v", c.name, c.printed, show(got), flags, c.want, c.flags)
		}
	}
}

func TestOnRequest(t *testing.T) {
	for printed, want := range map[string]bool{"MRP": true, "M.R.P.": true, "As per size": true, "Market price": true,
		"MRP 20": false, "80": false, "": false, "ask us": false} {
		if got := onRequest(printed); got != want {
			t.Errorf("%q: %v", printed, got)
		}
	}
}

func FuzzParsePrices(f *testing.F) {
	for _, s := range []string{"Half 150 / Full 260", "₹80/-", "((/))", "1,2,3", "\xff\xfe 5", "99999999999999999999"} {
		f.Add("Roti (a / b)", s)
	}
	f.Fuzz(func(t *testing.T, name, printed string) {
		prices, _ := ParsePrices(name, printed, labels)
		if len(prices) > 6 {
			t.Errorf("%d prices", len(prices))
		}
		for _, p := range prices {
			if p.AmountPaise <= 0 || p.AmountPaise > 100_000_000 {
				t.Errorf("amount %d", p.AmountPaise)
			}
		}
	})
}
