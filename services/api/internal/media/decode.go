package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"

	"golang.org/x/image/webp"
)

const (
	// maxPixels is the largest photo that is decoded (doc 03 §8).
	maxPixels = 50_000_000
	// maxDecodeBytes keeps the worker below its 900 MB; an ordinary
	// progressive photo of maxPixels takes just this.
	maxDecodeBytes = 750_000_000
	// maxScans of a JPEG: a progressive photo has about ten.
	maxScans = 100
	// maxSide is the longer side of a page picture.
	maxSide     = 3000
	pageQuality = 85
)

// rejection is why a file is refused; its text is what the upload records.
type rejection string

func (r rejection) Error() string { return string(r) }

const (
	errTooLarge          = rejection("too_large")
	errWrongType         = rejection("wrong_type")
	errHEIC              = rejection("heic_not_supported")
	errTooManyPixels     = rejection("too_many_pixels")
	errTooManyPages      = rejection("too_many_pages")
	errPasswordProtected = rejection("password_protected")
	errUnreadable        = rejection("unreadable")
)

// decoders reads a photo's size from its header, and the photo.
var decoders = map[string]struct {
	config func(io.Reader) (image.Config, error)
	decode func(io.Reader) (image.Image, error)
}{
	typeJPEG: {jpeg.DecodeConfig, jpeg.Decode},
	typePNG:  {png.DecodeConfig, png.Decode},
	typeWebP: {webp.DecodeConfig, webp.Decode},
}

// photo decodes a picture into its page: upright, at most maxSide on the
// longer side, on white. It returns the upright size of the file's picture
// too. The pixels are counted from the header, before anything is decoded.
func photo(data []byte, contentType string) (page *image.RGBA, width, height int, err error) {
	return picture(data, contentType, false)
}

// picture is photo; with clear, what is clear in the file stays clear.
func picture(data []byte, contentType string, clear bool) (page *image.RGBA, width, height int, err error) {
	d, ok := decoders[contentType]
	if !ok {
		return nil, 0, 0, errWrongType
	}
	cfg, err := d.config(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return nil, 0, 0, errUnreadable
	}
	if cfg.Width > maxPixels/cfg.Height {
		return nil, cfg.Width, cfg.Height, errTooManyPixels
	}
	if contentType == typeJPEG {
		if err := jpegCost(data, cfg.Width*cfg.Height); err != nil {
			return nil, cfg.Width, cfg.Height, err
		}
	}
	src, err := d.decode(bytes.NewReader(data))
	if err != nil {
		return nil, cfg.Width, cfg.Height, errUnreadable
	}
	wide, ok := src.(image.RGBA64Image)
	if !ok {
		return nil, cfg.Width, cfg.Height, errUnreadable
	}
	orientation := 1
	if contentType == typeJPEG {
		orientation = exifOrientation(data)
	}
	width, height = cfg.Width, cfg.Height
	if orientation >= 5 { // a quarter turn
		width, height = height, width
	}
	return upright(shrink(wide, clear), orientation), width, height, nil
}

// jpegCost refuses a JPEG that Go could only decode with more time or memory
// than the worker has, from its markers alone. A decode cannot be stopped, and
// a progressive one keeps 4 bytes per pixel and component until it ends.
func jpegCost(data []byte, pixels int) error {
	scans, components, progressive, converted := 0, 0, false, false
	for i := 2; i+4 <= len(data); {
		marker := data[i+1]
		// What a scan holds, up to the next marker: 0 and the restart marks belong to it.
		if data[i] != 0xff || marker == 0 || marker == 0xff || (marker >= 0xd0 && marker <= 0xd7) {
			i++
			continue
		}
		if marker == 0xd9 { // end of the picture
			break
		}
		end := min(i+2+int(binary.BigEndian.Uint16(data[i+2:])), len(data))
		body := data[i+4 : max(i+4, end)]
		switch {
		case marker == 0xda:
			if scans++; scans > maxScans {
				return errUnreadable
			}
		case marker >= 0xc0 && marker <= 0xc2 && len(body) >= 6:
			progressive, components = marker == 0xc2, int(body[5])
			ids := body[6:]
			converted = converted || (len(ids) >= 9 && ids[0] == 'R' && ids[3] == 'G' && ids[6] == 'B')
		case marker == 0xee && len(body) >= 12 && bytes.HasPrefix(body, []byte("Adobe")):
			converted = converted || body[11] == 0 // stored as RGB or CMYK
		}
		i = max(i+4, end)
	}
	perPixel := components
	if progressive {
		perPixel += 4 * components
	}
	if components == 4 || (components == 3 && converted) {
		perPixel += 4 // a second copy with the colors converted
	}
	if perPixel*pixels > maxDecodeBytes {
		return errTooManyPixels
	}
	return nil
}

// shrink copies src at most maxSide wide and high, onto white unless clear.
// Each pixel is the average of the area it covers, which needs no buffer
// besides the result.
func shrink(src image.RGBA64Image, clear bool) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := sw, sh
	if long := max(sw, sh); long > maxSide {
		dw, dh = max(1, sw*maxSide/long), max(1, sh*maxSide/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		y0, y1 := b.Min.Y+y*sh/dh, b.Min.Y+(y+1)*sh/dh
		for x := range dw {
			x0, x1 := b.Min.X+x*sw/dw, b.Min.X+(x+1)*sw/dw
			var r, g, bl, a uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					c := src.RGBA64At(sx, sy)
					r, g, bl, a = r+uint64(c.R), g+uint64(c.G), bl+uint64(c.B), a+uint64(c.A)
				}
			}
			n := uint64((y1 - y0) * (x1 - x0))         //nolint:gosec // G115: a positive area.
			paper, alpha := 0xffff-a/n, uint64(0xffff) // what shows through a clear pixel
			if clear {
				paper, alpha = 0, a/n
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8((r/n + paper) >> 8),  //nolint:gosec // G115: premultiplied, so at most 0xffff.
				G: uint8((g/n + paper) >> 8),  //nolint:gosec // G115: as above.
				B: uint8((bl/n + paper) >> 8), //nolint:gosec // G115: as above.
				A: uint8(alpha >> 8),          //nolint:gosec // G115: at most 0xffff.
			})
		}
	}
	return dst
}

// upright turns and mirrors a picture as its Exif orientation says (1 to 8).
func upright(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch orientation {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.SetRGBA(dx, dy, src.RGBAAt(x, y))
		}
	}
	return dst
}

// exifOrientation reads the orientation mark of a JPEG, 1 when there is none
// or the block cannot be read.
func exifOrientation(data []byte) int {
	for i := 2; i+4 <= len(data) && data[i] == 0xff; {
		marker := data[i+1]
		if marker == 0xff { // fill byte
			i++
			continue
		}
		if marker == 0xda || marker == 0xd9 { // the picture itself
			break
		}
		end := i + 2 + int(binary.BigEndian.Uint16(data[i+2:]))
		if end < i+4 || end > len(data) {
			break
		}
		if body := data[i+4 : end]; marker == 0xe1 && bytes.HasPrefix(body, []byte("Exif\x00\x00")) {
			return tiffOrientation(body[6:])
		}
		i = end
	}
	return 1
}

// tiffOrientation reads tag 0x0112 of the first directory of a TIFF block.
func tiffOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	dir := int64(order.Uint32(tiff[4:]))
	if dir+2 > int64(len(tiff)) {
		return 1
	}
	entries := int(order.Uint16(tiff[dir:]))
	for i := range entries {
		at := dir + 2 + int64(i)*12
		if at+12 > int64(len(tiff)) {
			break
		}
		if order.Uint16(tiff[at:]) == 0x0112 {
			if o := int(order.Uint16(tiff[at+8:])); o >= 1 && o <= 8 {
				return o
			}
			break
		}
	}
	return 1
}
