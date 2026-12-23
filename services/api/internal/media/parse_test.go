package media

import (
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

func TestSniff(t *testing.T) {
	for name, c := range map[string]struct{ data, want string }{
		"jpeg":          {"\xff\xd8\xff\xe0rest", "image/jpeg"},
		"png":           {"\x89PNG\r\n\x1a\nrest", "image/png"},
		"webp":          {"RIFF\x00\x00\x00\x00WEBPVP8 ", "image/webp"},
		"pdf":           {"%PDF-1.7\n", "application/pdf"},
		"heic":          {"\x00\x00\x00\x18ftypheic", "image/heic"},
		"heif":          {"\x00\x00\x00\x18ftypmif1", "image/heic"},
		"avi":           {"RIFF\x00\x00\x00\x00AVI LIST", ""},
		"mp4":           {"\x00\x00\x00\x18ftypisom", ""},
		"pdf not first": {" %PDF-1.7", ""},
		"text":          {"Idli 40", ""},
		"nothing":       {"", ""},
		"cut short":     {"\xff\xd8", ""},
	} {
		if got := sniff([]byte(c.data)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Each mark says how the stored picture must be turned to be upright. The
// stored picture is 3 by 2 with one marked pixel at (0, 0).
func TestUpright(t *testing.T) {
	mark := color.RGBA{0xff, 0, 0, 0xff}
	for orientation, want := range map[int]struct{ w, h, x, y int }{
		0: {3, 2, 0, 0}, 1: {3, 2, 0, 0}, 2: {3, 2, 2, 0}, 3: {3, 2, 2, 1}, 4: {3, 2, 0, 1},
		5: {2, 3, 0, 0}, 6: {2, 3, 1, 0}, 7: {2, 3, 1, 2}, 8: {2, 3, 0, 2}, 9: {3, 2, 0, 0},
	} {
		src := image.NewRGBA(image.Rect(0, 0, 3, 2))
		src.SetRGBA(0, 0, mark)
		got := upright(src, orientation)
		if got.Bounds().Dx() != want.w || got.Bounds().Dy() != want.h || got.RGBAAt(want.x, want.y) != mark {
			t.Errorf("orientation %d: %v, mark not at (%d, %d)", orientation, got.Bounds(), want.x, want.y)
		}
	}
}

// exifJPEG is the start of a JPEG whose Exif block says orientation.
func exifJPEG(order binary.AppendByteOrder, mark string, orientation uint16) []byte {
	tiff := order.AppendUint16([]byte(mark), 42)
	tiff = order.AppendUint32(tiff, 8)
	tiff = order.AppendUint16(tiff, 1)
	tiff = order.AppendUint16(tiff, 0x0112)
	tiff = order.AppendUint16(tiff, 3)
	tiff = order.AppendUint32(tiff, 1)
	tiff = order.AppendUint16(tiff, orientation)
	tiff = append(tiff, 0, 0, 0, 0, 0, 0)
	body := append([]byte("Exif\x00\x00"), tiff...)
	out := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x04, 'J', 'F', 0xff, 0xe1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(body)+2)) //nolint:gosec // G115: a few bytes.
	return append(out, body...)
}

func TestExifOrientation(t *testing.T) {
	little := exifJPEG(binary.LittleEndian, "II", 6)
	for name, c := range map[string]struct {
		data []byte
		want int
	}{
		"little endian":      {little, 6},
		"big endian":         {exifJPEG(binary.BigEndian, "MM", 8), 8},
		"out of range":       {exifJPEG(binary.BigEndian, "MM", 40), 1},
		"no exif":            {[]byte{0xff, 0xd8, 0xff, 0xd9}, 1},
		"cut in the block":   {little[:len(little)-20], 1},
		"a length too short": {[]byte{0xff, 0xd8, 0xff, 0xe1, 0x00, 0x01}, 1},
		"not a jpeg":         {[]byte("Idli 40"), 1},
	} {
		if got := exifOrientation(c.data); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func FuzzSniffAndOrientation(f *testing.F) {
	f.Add(exifJPEG(binary.LittleEndian, "II", 6))
	f.Add(exifJPEG(binary.BigEndian, "MM", 8))
	f.Add([]byte("\xff\xd8\xff\xe1\xff\xffExif\x00\x00II*\x00\xff\xff\xff\xff"))
	f.Add([]byte("%PDF-"))
	f.Fuzz(func(t *testing.T, data []byte) {
		sniff(data)
		if o := exifOrientation(data); o < 1 || o > 8 {
			t.Errorf("orientation %d", o)
		}
	})
}
