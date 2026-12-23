package httpx

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

var errCursor = errors.New("malformed cursor")

// EncodeCursor is where a list resumes: base64url of "<microseconds since the
// epoch>.<id>" of the last row of a page. It holds no secret and decides
// nothing but where to resume.
func EncodeCursor(at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(at.UnixMicro(), 10) + "." + id.String()))
}

// DecodeCursor reads a cursor of EncodeCursor.
func DecodeCursor(s string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, uuid.Nil, errCursor
	}
	micro, rest, ok := strings.Cut(string(raw), ".")
	if !ok {
		return time.Time{}, uuid.Nil, errCursor
	}
	us, err := strconv.ParseInt(micro, 10, 64)
	if err != nil {
		return time.Time{}, uuid.Nil, errCursor
	}
	id, err := uuid.Parse(rest)
	if err != nil {
		return time.Time{}, uuid.Nil, errCursor
	}
	return time.UnixMicro(us).UTC(), id, nil
}
