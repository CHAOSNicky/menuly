package media_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	gwebp "github.com/gen2brain/webp"
	"golang.org/x/image/webp"

	"github.com/chaosnicky/menuly/services/api/internal/media"
)

// decodeRendition reads a small picture with a decoder that did not write it.
func decodeRendition(t *testing.T, format string, data []byte) image.Image {
	t.Helper()
	decode := jpeg.Decode
	if format == "webp" {
		decode = webp.Decode
	}
	img, err := decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode %s: %v", format, err)
	}
	return img
}

func isWhite(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r > 0xd000 && g > 0xd000 && b > 0xd000
}

// corners fails unless the picture still has its red top-left quarter and
// white elsewhere.
func corners(t *testing.T, name string, img image.Image) {
	t.Helper()
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if !isRed(img.At(w/4, h/4)) {
		t.Errorf("%s: the top left is %v, want red", name, img.At(w/4, h/4))
	}
	for _, p := range []image.Point{{X: w * 3 / 4, Y: h / 4}, {X: w / 4, Y: h * 3 / 4}, {X: w * 3 / 4, Y: h * 3 / 4}} {
		if !isWhite(img.At(p.X, p.Y)) {
			t.Errorf("%s: %v is %v, want white", name, p, img.At(p.X, p.Y))
		}
	}
}

func TestRenditionSizes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		w, h int
		want map[int]int // height by width
	}{
		"a large photo":             {3000, 2000, map[int]int{192: 128, 320: 213, 640: 427, 1280: 853}},
		"just over the smallest":    {500, 400, map[int]int{192: 154, 320: 256, 500: 400}},
		"smaller than them all":     {150, 100, map[int]int{150: 100}},
		"very tall":                 {40, 3000, map[int]int{40: 3000}},
		"exactly the largest":       {1280, 720, map[int]int{192: 108, 320: 180, 640: 360, 1280: 720}},
		"very wide, at least 1 row": {3000, 2, map[int]int{192: 1, 320: 1, 640: 1, 1280: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := media.Renditions(corner(tc.w, tc.h))
			if err != nil {
				t.Fatal(err)
			}
			seen := map[string]bool{}
			for _, r := range got {
				seen[fmt.Sprintf("%s %d", r.Format, r.Width)] = true
				want, ok := tc.want[r.Width]
				if !ok || r.Height < want-1 || r.Height > want+1 || r.Height < 1 {
					t.Errorf("%s is %d by %d, want one of %v", r.Format, r.Width, r.Height, tc.want)
				}
				size(t, decodeRendition(t, r.Format, r.Data), r.Width, r.Height)
			}
			for w := range tc.want {
				for _, f := range []string{"webp", "jpeg"} {
					if !seen[fmt.Sprintf("%s %d", f, w)] {
						t.Errorf("no %s of width %d", f, w)
					}
				}
			}
			if len(got) != 2*len(tc.want) {
				t.Errorf("%d pictures, want %d", len(got), 2*len(tc.want))
			}
		})
	}
}

func TestRenditionFormats(t *testing.T) {
	t.Parallel()
	got, err := media.Renditions(corner(1600, 1200))
	if err != nil {
		t.Fatal(err)
	}
	formats := map[string]int{}
	for _, r := range got {
		formats[r.Format]++
		img := decodeRendition(t, r.Format, r.Data)
		size(t, img, r.Width, r.Height)
		corners(t, fmt.Sprintf("%s %d", r.Format, r.Width), img)
	}
	if formats["webp"] != 4 || formats["jpeg"] != 4 || len(formats) != 2 {
		t.Errorf("formats %v, want four of webp and of jpeg", formats)
	}
}

// The release has no C code: the build tag nodynamic keeps the encoder from
// looking for a WebP library on the machine.
func TestEncoderUsesNoSystemLibrary(t *testing.T) {
	t.Parallel()
	if err := gwebp.Dynamic(); err == nil || err.Error() != "webp: dynamic disabled" {
		t.Errorf("webp.Dynamic() answers %v, want webp: dynamic disabled (build with -tags nodynamic)", err)
	}
}
