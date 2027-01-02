package qrsvg

import (
	"net/http"
	"strconv"
)

// Write answers with the QR code of content as an image: format is "svg" or
// "png", the PNG is pixels wide, and download sends it as a file named
// fileName.format. An error means nothing was written.
func Write(w http.ResponseWriter, content, format, fileName string, pixels int, download bool) error {
	var body []byte
	var err error
	contentType := "image/png"
	if format == "svg" {
		var svg string
		svg, err = SVG(content)
		body, contentType = []byte(svg), "image/svg+xml"
	} else {
		body, err = PNG(content, pixels)
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", contentType)
	if download {
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(fileName+"."+format))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	return nil
}
