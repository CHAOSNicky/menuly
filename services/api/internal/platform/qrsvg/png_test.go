package qrsvg

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/boombuler/barcode/qr"
)

// The PNG shows the QR matrix of its content: every module's centre has the
// module's colour and the quiet zone is white.
func TestPNGDrawsTheMatrix(t *testing.T) {
	const content, pixels = "https://menuly.co.in/q/abcdefghjkmn", 1024
	out, err := PNG(content, pixels)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != pixels || img.Bounds().Dy() != pixels {
		t.Fatalf("size %v", img.Bounds())
	}
	code, err := qr.Encode(content, qr.M, qr.Auto)
	if err != nil {
		t.Fatal(err)
	}
	n := code.Bounds().Dx()
	size := n + 2*QuietZone
	scale := pixels / size
	margin := (pixels - size*scale) / 2
	for y := -QuietZone; y < n+QuietZone; y++ {
		for x := -QuietZone; x < n+QuietZone; x++ {
			r, _, _, _ := img.At(margin+(x+QuietZone)*scale+scale/2, margin+(y+QuietZone)*scale+scale/2).RGBA()
			want := x >= 0 && y >= 0 && x < n && y < n && dark(code.At(x, y))
			if (r < 0x8000) != want {
				t.Fatalf("module %d,%d: dark=%v want %v", x, y, r < 0x8000, want)
			}
		}
	}
}

func TestPNGRefusesTooSmall(t *testing.T) {
	if _, err := PNG("https://menuly.co.in/q/abcdefghjkmn", 10); err == nil {
		t.Fatal("10 pixels cannot hold the code")
	}
}
