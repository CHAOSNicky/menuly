package media

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

const (
	maxPages = 30
	pdfDPI   = 200
	// pdfMemoryPages bounds what the PDF library can take: 8192 pages of
	// 64 KiB are 512 MiB, inside the worker's 900 MB.
	pdfMemoryPages = 8192
)

// pdfPool holds PDFium compiled to WebAssembly, one instance at a time. The
// module sees no file of the host and no network: a file that breaks the
// library stays inside it.
var pdfPool = sync.OnceValues(func() (pdfium.Pool, error) {
	return webassembly.Init(webassembly.Config{
		MaxIdle: 1, MaxTotal: 1,
		FSConfig: wazero.NewFSConfig(),
		RuntimeConfig: wazero.NewRuntimeConfig().
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
			WithMemoryLimitPages(pdfMemoryPages).
			WithCloseOnContextDone(true),
		Stdout: io.Discard, Stderr: io.Discard,
	})
})

// renderPDF draws each page at 200 dpi, at most maxSide on the longer side,
// and gives it to emit, one page in memory at a time. The picture is only
// valid inside emit.
func renderPDF(ctx context.Context, data []byte, emit func(no int, page *image.RGBA) error) (err error) {
	pool, err := pdfPool()
	if err != nil {
		return fmt.Errorf("start the PDF library: %w", err)
	}
	instance, err := pool.GetInstance(time.Minute)
	if err != nil {
		return fmt.Errorf("start the PDF library: %w", err)
	}
	// The job's deadline stops a page that never ends.
	stop := context.AfterFunc(ctx, func() { _ = instance.Kill() })
	defer func() {
		if stop() {
			_ = instance.Close()
		}
		if cause := ctx.Err(); cause != nil {
			err = cause // not the file's fault: the job is tried again
		}
	}()

	doc, err := instance.OpenDocument(&requests.OpenDocument{File: &data})
	if errors.Is(err, pdfiumerrors.ErrPassword) {
		return errPasswordProtected
	}
	if err != nil {
		return errUnreadable
	}
	count, err := instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	switch {
	case err != nil || count.PageCount < 1:
		return errUnreadable
	case count.PageCount > maxPages:
		return errTooManyPages
	}
	for i := range count.PageCount {
		page := requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}}
		points, err := instance.GetPageSize(&requests.GetPageSize{Page: page})
		if err != nil || !(points.Width > 0) || !(points.Height > 0) {
			return errUnreadable
		}
		scale := min(float64(pdfDPI)/72, maxSide/math.Max(points.Width, points.Height))
		drawn, err := instance.RenderPageInPixels(&requests.RenderPageInPixels{Page: page,
			Width:  max(1, int(math.Round(points.Width*scale))),
			Height: max(1, int(math.Round(points.Height*scale)))})
		if err != nil {
			return errUnreadable
		}
		picture, ok := drawn.Result.RenderedImage.(*image.RGBA)
		if !ok {
			drawn.Cleanup()
			return errUnreadable
		}
		err = emit(i+1, picture)
		drawn.Cleanup()
		if err != nil {
			return err
		}
	}
	return nil
}
