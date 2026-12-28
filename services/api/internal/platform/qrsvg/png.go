package qrsvg

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"github.com/boombuler/barcode/qr"
)

// PNG encodes content as SVG does and returns a square black and white PNG of
// pixels × pixels. The modules are whole pixels; what is left over widens the
// quiet zone.
func PNG(content string, pixels int) ([]byte, error) {
	code, err := qr.Encode(content, qr.M, qr.Auto)
	if err != nil {
		return nil, fmt.Errorf("qrsvg: encode: %w", err)
	}
	n := code.Bounds().Dx()
	size := n + 2*QuietZone
	scale := pixels / size
	if scale < 1 {
		return nil, fmt.Errorf("qrsvg: %d pixels cannot hold %d modules", pixels, size)
	}
	margin := (pixels-size*scale)/2 + QuietZone*scale
	img := image.NewPaletted(image.Rect(0, 0, pixels, pixels), color.Palette{color.White, color.Black})
	for y := range n {
		for x := range n {
			if !dark(code.At(x, y)) {
				continue
			}
			for dy := range scale {
				for dx := range scale {
					img.SetColorIndex(margin+x*scale+dx, margin+y*scale+dy, 1)
				}
			}
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("qrsvg: png: %w", err)
	}
	return out.Bytes(), nil
}
