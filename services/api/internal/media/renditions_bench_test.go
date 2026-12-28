package media_test

import (
	"bytes"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/media"
)

// noise is smooth random detail: a grid of random values, joined up. A sum of
// a few of them looks enough like food and cloth to cost what a photo costs.
type noise struct {
	cell, cols int
	v          []float32
}

func newNoise(r *rand.Rand, w, h, cell int) noise {
	n := noise{cell: cell, cols: w/cell + 2}
	n.v = make([]float32, n.cols*(h/cell+2))
	for i := range n.v {
		n.v[i] = r.Float32()*2 - 1
	}
	return n
}

func (n noise) at(x, y int) float32 {
	cx, cy := x/n.cell, y/n.cell
	fx, fy := float32(x%n.cell)/float32(n.cell), float32(y%n.cell)/float32(n.cell)
	i := cy*n.cols + cx
	top := n.v[i] + (n.v[i+1]-n.v[i])*fx
	bottom := n.v[i+n.cols] + (n.v[i+n.cols+1]-n.v[i+n.cols])*fx
	return top + (bottom-top)*fy
}

func clamp(v float32) uint8 { return uint8(min(max(v, 0), 255)) }

// madeUpPhoto is a JPEG of w by h as a phone would save one: a warm dish on a
// cloth, with detail at several sizes and grain on every pixel. It is drawn
// as the planes a JPEG holds, so that making it costs little memory.
func madeUpPhoto(tb testing.TB, w, h int) []byte {
	tb.Helper()
	r := rand.New(rand.NewPCG(uint64(w), uint64(h))) //nolint:gosec // G404: a made-up picture, not a secret.
	img := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	broad, mid, fine := newNoise(r, w, h, w/12), newNoise(r, w, h, 40), newNoise(r, w, h, 6)
	cx, cy, radius := w/2, h/2, h*2/5
	for y := range h {
		for x := range w {
			dish := (x-cx)*(x-cx)+(y-cy)*(y-cy) < radius*radius
			luma := 150 + 50*broad.at(x, y) + 18*fine.at(x, y)
			if dish {
				luma = 120 + 40*broad.at(x, y) + 45*mid.at(x, y) + 30*fine.at(x, y)
			}
			img.Y[img.YOffset(x, y)] = clamp(luma + float32(r.IntN(9)-4))
			if x%2 == 0 && y%2 == 0 {
				c := img.COffset(x, y)
				blue, red := float32(122), float32(134)
				if dish {
					blue, red = 100, 165
				}
				img.Cb[c] = clamp(blue + 14*mid.at(x, y))
				img.Cr[c] = clamp(red + 14*broad.at(x, y))
			}
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

// BenchmarkPhotoBatch is the 60 photos of D-83, one at a time as the worker
// takes them, from the file's bytes to its small pictures; storage is left
// out. Half of the 12 megapixel ones are held sideways, as phones save them.
// Run once, with the worker's memory limit:
//
//	GOMAXPROCS=1 GOMEMLIMIT=700MiB /usr/bin/time -v <test binary> \
//	  -test.run '^$' -test.bench PhotoBatch -test.benchtime 1x
func BenchmarkPhotoBatch(b *testing.B) {
	small := madeUpPhoto(b, 4000, 3000) // 12 megapixels
	batch := []struct {
		count int
		data  []byte
	}{
		{20, small},
		{20, withExif(small, 6)},
		{15, madeUpPhoto(b, 6000, 4000)}, // 24
		{5, madeUpPhoto(b, 8000, 6000)},  // 48
	}
	for _, p := range batch {
		b.Logf("%d photos of %d kB", p.count, len(p.data)/1000)
	}
	for b.Loop() {
		for _, p := range batch {
			for range p.count {
				page, _, _, err := media.Photo(p.data, "image/jpeg")
				if err != nil {
					b.Fatal(err)
				}
				if _, err := media.Renditions(page); err != nil {
					b.Fatal(err)
				}
			}
		}
	}
}
