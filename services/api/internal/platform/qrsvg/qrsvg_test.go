package qrsvg_test

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/platform/qrsvg"
)

const uri = "otpauth://totp/Menuly:owner@example.test?algorithm=SHA1&digits=6&issuer=Menuly&period=30&secret=CHANGEMECHANGEMECHANGEMECHANGEME"

var runPattern = regexp.MustCompile(`M(\d+) (\d+)h(\d+)v1h-(\d+)z`)

// grid reads the dark modules back from the path of the SVG.
func grid(t *testing.T, svg string) (size int, dark map[[2]int]bool) {
	t.Helper()
	var doc struct {
		ViewBox string `xml:"viewBox,attr"`
		Rect    struct {
			Fill string `xml:"fill,attr"`
		} `xml:"rect"`
		Path struct {
			D    string `xml:"d,attr"`
			Fill string `xml:"fill,attr"`
		} `xml:"path"`
	}
	if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
		t.Fatalf("not XML: %v", err)
	}
	if _, err := fmt.Sscanf(doc.ViewBox, "0 0 %d %d", &size, &size); err != nil {
		t.Fatalf("viewBox %q", doc.ViewBox)
	}
	if doc.Rect.Fill != "#fff" || doc.Path.Fill != "#000" {
		t.Fatalf("colours: %q %q", doc.Rect.Fill, doc.Path.Fill)
	}
	dark = map[[2]int]bool{}
	if rest := runPattern.ReplaceAllString(doc.Path.D, ""); rest != "" {
		t.Fatalf("unexpected path data %q", rest)
	}
	for _, m := range runPattern.FindAllStringSubmatch(doc.Path.D, -1) {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		n, _ := strconv.Atoi(m[3])
		if m[3] != m[4] {
			t.Fatalf("run %q not closed", m[0])
		}
		for i := range n {
			dark[[2]int{x + i, y}] = true
		}
	}
	return size, dark
}

func TestSVGIsAQRCodeWithQuietZone(t *testing.T) {
	svg, err := qrsvg.SVG(uri)
	if err != nil {
		t.Fatal(err)
	}
	size, dark := grid(t, svg)
	const q = qrsvg.QuietZone
	modules := size - 2*q
	if modules < 21 || (modules-17)%4 != 0 {
		t.Fatalf("%d modules is no QR version", modules)
	}
	for p := range dark {
		if p[0] < q || p[1] < q || p[0] >= size-q || p[1] >= size-q {
			t.Fatalf("dark module %v in the quiet zone", p)
		}
	}
	// The three finder patterns: a dark 7×7 ring around a 3×3 core.
	for _, origin := range [][2]int{{q, q}, {size - q - 7, q}, {q, size - q - 7}} {
		for dy := range 7 {
			for dx := range 7 {
				ring := dx == 0 || dy == 0 || dx == 6 || dy == 6
				core := dx >= 2 && dx <= 4 && dy >= 2 && dy <= 4
				want := ring || core
				if got := dark[[2]int{origin[0] + dx, origin[1] + dy}]; got != want {
					t.Fatalf("finder at %v: module (%d,%d) dark=%v", origin, dx, dy, got)
				}
			}
		}
	}
}

func TestSVGHasNoExternalReference(t *testing.T) {
	svg, err := qrsvg.SVG(uri)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(svg, `<svg xmlns="http://www.w3.org/2000/svg" `) {
		t.Fatalf("start: %.60s", svg)
	}
	rest := strings.Replace(svg, `xmlns="http://www.w3.org/2000/svg"`, "", 1)
	for _, bad := range []string{"http", "href", "<image", "<script", "url(", "style", "otpauth", "CHANGEME"} {
		if strings.Contains(rest, bad) {
			t.Errorf("SVG holds %q", bad)
		}
	}
}

func TestSVGDiffersByContent(t *testing.T) {
	a, _ := qrsvg.SVG(uri)
	b, _ := qrsvg.SVG(uri + "X")
	if a == b {
		t.Fatal("two contents gave the same code")
	}
	c, _ := qrsvg.SVG(uri)
	if a != c {
		t.Fatal("the same content gave two codes")
	}
}

func TestSVGRefusesOversizedContent(t *testing.T) {
	if _, err := qrsvg.SVG(strings.Repeat("x", 5000)); err == nil {
		t.Fatal("no error for content beyond the largest QR version")
	}
}
