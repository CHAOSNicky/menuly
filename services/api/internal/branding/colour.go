package branding

import (
	"math"
	"strconv"
)

// The two designs (D-190) and the background each draws a main colour on.
const (
	TemplateEmber   = "ember"
	TemplateBlossom = "blossom"
)

var backgrounds = map[string]string{TemplateEmber: "#0d0a08", TemplateBlossom: "#fbf6ec"}

// minContrast is what a main colour needs against its design's background: it
// draws controls and large text (QR-5).
const minContrast = 3.0

// Contrast is the WCAG contrast of two colours written #rrggbb, from 1 to 21.
// A value that is not such a colour counts as black.
func Contrast(a, b string) float64 {
	hi, lo := luminance(a), luminance(b)
	if hi < lo {
		hi, lo = lo, hi
	}
	return (hi + 0.05) / (lo + 0.05)
}

func luminance(colour string) float64 {
	if len(colour) != 7 {
		return 0
	}
	n, err := strconv.ParseUint(colour[1:], 16, 32)
	if err != nil {
		return 0
	}
	linear := func(shift int) float64 {
		c := float64((n>>shift)&0xff) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(16) + 0.7152*linear(8) + 0.0722*linear(0)
}
