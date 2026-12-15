// Package qrsvg renders a QR code as a self-contained SVG: one white
// background and one black path, no images, scripts, styles or external
// references. The module matrix comes from github.com/boombuler/barcode/qr.
package qrsvg

import (
	"fmt"
	"strings"

	"github.com/boombuler/barcode/qr"
)

// QuietZone is the white border, in modules, that scanners need (ISO/IEC
// 18004 asks for four).
const QuietZone = 4

// SVG encodes content at error correction level M and returns the SVG. Each
// module is one user unit; the viewBox includes the quiet zone, so the image
// scales to any size.
func SVG(content string) (string, error) {
	code, err := qr.Encode(content, qr.M, qr.Auto)
	if err != nil {
		return "", fmt.Errorf("qrsvg: encode: %w", err)
	}
	n := code.Bounds().Dx()
	size := n + 2*QuietZone
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, size, size)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, size, size)
	for y := range n {
		for x := 0; x < n; {
			if !dark(code.At(x, y)) {
				x++
				continue
			}
			run := 1
			for x+run < n && dark(code.At(x+run, y)) {
				run++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", x+QuietZone, y+QuietZone, run, run)
			x += run
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

// dark reports a module drawn in the foreground colour.
func dark(c interface{ RGBA() (r, g, b, a uint32) }) bool {
	r, _, _, _ := c.RGBA()
	return r < 0x8000
}
