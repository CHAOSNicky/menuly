package media

// The small pictures of a dish photo, a logo and a cover (D-30): WebP and JPEG
// at a few widths, made by the worker when it checks the file (doc 03 §8).

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"slices"

	"github.com/gen2brain/webp" // libwebp translated to Go; built with -tags nodynamic, so no library of the machine is used
	"golang.org/x/image/draw"
)

// The widths of the small pictures of each kind, narrowest first.
var (
	renditionWidths = []int{192, 320, 640, 1280} // a dish photo; the narrowest for a thumbnail on a phone (QR-4)
	logoWidths      = []int{96, 192, 384}
	coverWidths     = []int{640, 1280}
)

const (
	webpQuality = 80
	webpMethod  = 4 // the library's balance of time and size
	jpegQuality = 82

	formatWebP = "webp"
	formatJPEG = "jpeg"
)

// Rendition is one small picture.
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
// all that are narrower, and w itself when it is no wider than the widest. No
// picture is enlarged.
func widthsFor(w int, all []int) []int {
	widest := all[len(all)-1]
	widths := slices.DeleteFunc(slices.Clone(all), func(r int) bool { return r >= w })
	if w <= widest {
		widths = append(widths, w)
	}
	return widths
}

// renditions makes the small pictures of a dish photo from page, a whole
// picture as photo returns it: upright, on white and opaque.
func renditions(page *image.RGBA) ([]Rendition, error) {
	return renditionsAt(page, renditionWidths, false)
}

// renditionsAt makes the small pictures of page at the widths. With clear, the
// WebP keeps what is clear in page and the JPEG, which cannot, lies on white.
// Neither encoder writes metadata.
func renditionsAt(page *image.RGBA, widths []int, clear bool) ([]Rendition, error) {
	w, h := page.Bounds().Dx(), page.Bounds().Dy()
	var out []Rendition
	for _, width := range widthsFor(w, widths) {
		small := page
		if width != w {
			small = image.NewRGBA(image.Rect(0, 0, width, max(1, (h*width+w/2)/w)))
			draw.CatmullRom.Scale(small, small.Bounds(), page, page.Bounds(), draw.Src, nil)
		}
		height := small.Bounds().Dy()
		var forWebP, forJPEG image.Image = small, small
		if clear {
			// The WebP library reads colours that are not multiplied by their
			// alpha, as image.RGBA's are.
			forWebP, forJPEG = straight(small), onWhite(small)
		}
		var asWebP, asJPEG bytes.Buffer
		if err := webp.Encode(&asWebP, forWebP, webp.Options{Quality: webpQuality, Method: webpMethod}); err != nil {
			return nil, fmt.Errorf("encode the webp of width %d: %w", width, err)
		}
		if err := jpeg.Encode(&asJPEG, forJPEG, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return nil, fmt.Errorf("encode the jpeg of width %d: %w", width, err)
		}
		out = append(out,
			Rendition{Format: formatWebP, Width: width, Height: height, Data: asWebP.Bytes()},
			Rendition{Format: formatJPEG, Width: width, Height: height, Data: asJPEG.Bytes()})
	}
	return out, nil
}

func straight(src *image.RGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}

func onWhite(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Over)
	return dst
}
