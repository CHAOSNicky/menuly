package media

import "bytes"

// The content types the check knows, told from a file's first bytes; the
// declared type and the file name say nothing (doc 03 §8).
const (
	typeJPEG = "image/jpeg"
	typePNG  = "image/png"
	typeWebP = "image/webp"
	typeHEIC = "image/heic"
	typePDF  = "application/pdf"
)

// sniff returns the content type data starts as, or "".
func sniff(data []byte) string {
	at := func(i int, s string) bool { return len(data) >= i+len(s) && string(data[i:i+len(s)]) == s }
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return typeJPEG
	case at(0, "\x89PNG\r\n\x1a\n"):
		return typePNG
	case at(0, "RIFF") && at(8, "WEBP"):
		return typeWebP
	case at(0, "%PDF-"):
		return typePDF
	case at(4, "ftyp"):
		for _, brand := range []string{"heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1"} {
			if at(8, brand) {
				return typeHEIC
			}
		}
	}
	return ""
}
