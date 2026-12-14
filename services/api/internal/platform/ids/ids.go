// Package ids generates identifiers. Application IDs are UUIDv7 (doc 05 §1):
// time-ordered, so index inserts stay local.
package ids

import "github.com/google/uuid"

// New returns a new UUIDv7. It panics only if the system's random source
// fails, which the process cannot recover from.
func New() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		panic("ids: cannot generate a UUIDv7: " + err.Error())
	}
	return id
}
