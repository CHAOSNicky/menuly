package media

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"
)

// A job that runs out of time must give the only PDF instance back, or every
// later upload would wait for it.
func TestPDFStopsWhenTheJobEnds(t *testing.T) {
	pdf := []byte("%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj 2 0 obj<</Type/Pages/Kids[3 0 R 4 0 R]/Count 2>>endobj " +
		"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 72 72]>>endobj 4 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 72 72]>>endobj " +
		"trailer<</Root 1 0 R>>")
	ctx, cancel := context.WithCancel(context.Background())
	pages := 0
	err := renderPDF(ctx, pdf, func(int, *image.RGBA) error {
		pages++
		cancel()
		time.Sleep(100 * time.Millisecond) // let the instance be stopped
		return nil
	})
	if !errors.Is(err, context.Canceled) || pages != 1 {
		t.Fatalf("after %d pages: %v, want context.Canceled after 1", pages, err)
	}
	pages = 0
	if err := renderPDF(context.Background(), pdf, func(int, *image.RGBA) error { pages++; return nil }); err != nil || pages != 2 {
		t.Fatalf("the next file: %d pages, %v", pages, err)
	}
}
