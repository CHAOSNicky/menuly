package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// MaxJSONBody bounds the JSON body of a request in bytes.
const MaxJSONBody = 16 << 10

// DecodeJSON reads one JSON object of at most MaxJSONBody bytes into dst,
// refusing unknown fields and trailing data.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return DecodeJSONLimit(w, r, dst, MaxJSONBody)
}

// DecodeJSONLimit is DecodeJSON with a limit of its own, for the one route
// whose body is a list longer than MaxJSONBody holds (a batch of decisions).
func DecodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

// BadRequest answers 400 invalid_request: the body is not valid JSON of the
// expected shape.
func BadRequest(w http.ResponseWriter, r *http.Request) {
	WriteStatus(w, r, http.StatusBadRequest, "invalid_request")
}

// WriteJSON writes v as the JSON body of a response with status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
