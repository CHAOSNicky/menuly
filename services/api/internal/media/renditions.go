package media

// The small pictures of a dish photo (D-30): WebP and JPEG at a few widths,
// made by the worker when it checks the file (doc 03 §8).

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"slices"

	"github.com/gen2brain/webp" // libwebp translated to Go; built with -tags nodynamic, so no library of the machine is used
	"golang.org/x/image/draw"
)

// renditionWidths are the widths of the small pictures, narrowest first.
var renditionWidths = []int{320, 640, 1280}

const (
	webpQuality = 80
	webpMethod  = 4 // the library's balance of time and size
	jpegQuality = 82

	formatWebP = "webp"
	formatJPEG = "jpeg"
)

// Rendition is one small picture of a dish photo.
type Rendition struct {
	Format        string // webp or jpeg
	Width, Height int
	Data          []byte
}

// extension ends the key of a rendition.
func (r Rendition) extension() string {
	if r.Format == formatJPEG {
		return "jpg"
	}
	return r.Format
}

// widthsFor returns the widths to make of a picture that is w wide: those of
// renditionWidths that are narrower, and w itself when it is no wider than
// the widest. No picture is enlarged.
func widthsFor(w int) []int {
	widest := renditionWidths[len(renditionWidths)-1]
	widths := slices.DeleteFunc(slices.Clone(renditionWidths), func(r int) bool { return r >= w })
	if w <= widest {
		widths = append(widths, w)
	}
	return widths
}

// renditions makes the small pictures of page, a whole picture as photo
// returns it: upright, on white and opaque. Neither encoder writes metadata.
func renditions(page *image.RGBA) ([]Rendition, error) {
	w, h := page.Bounds().Dx(), page.Bounds().Dy()
	var out []Rendition
	for _, width := range widthsFor(w) {
		small := page
		if width != w {
			small = image.NewRGBA(image.Rect(0, 0, width, max(1, (h*width+w/2)/w)))
			draw.CatmullRom.Scale(small, small.Bounds(), page, page.Bounds(), draw.Src, nil)
		}
		height := small.Bounds().Dy()
		var asWebP, asJPEG bytes.Buffer
		if err := webp.Encode(&asWebP, small, webp.Options{Quality: webpQuality, Method: webpMethod}); err != nil {
			return nil, fmt.Errorf("encode the webp of width %d: %w", width, err)
		}
		if err := jpeg.Encode(&asJPEG, small, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return nil, fmt.Errorf("encode the jpeg of width %d: %w", width, err)
		}
		out = append(out,
			Rendition{Format: formatWebP, Width: width, Height: height, Data: asWebP.Bytes()},
			Rendition{Format: formatJPEG, Width: width, Height: height, Data: asJPEG.Bytes()})
	}
	return out, nil
}
