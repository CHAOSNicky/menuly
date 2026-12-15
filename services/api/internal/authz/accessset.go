package authz

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// maxAccessEntries bounds the set of internal.restaurant_accessed marks. A
// pair is only ever dropped early to make room, which can record the event
// again for a live session: a duplicate, never a lost event.
const maxAccessEntries = 10_000

type accessKey struct{ session, restaurant uuid.UUID }

// accessSet remembers the (session, restaurant) pairs whose first access is
// recorded (doc 09: internal.restaurant_accessed, once per session and
// restaurant). It lives in the process, so a restart may record a pair again.
//
// Growth is bounded two ways. Each entry carries the absolute expiry of its
// session, and every insertion first drops the entries of sessions that have
// expired; a session never comes back after that. If the set is still at its
// limit, the entries whose sessions expire soonest are dropped.
type accessSet struct {
	mu    sync.Mutex
	limit int
	seen  map[accessKey]time.Time // pair → expiry of its session
}

func newAccessSet(limit int) *accessSet {
	return &accessSet{limit: limit, seen: map[accessKey]time.Time{}}
}

func (s *accessSet) has(session, restaurant uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.seen[accessKey{session, restaurant}]
	return ok
}

func (s *accessSet) add(session, restaurant uuid.UUID, expires, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addLocked(accessKey{session, restaurant}, expires, now)
}

func (s *accessSet) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.seen)
}

// once runs record unless the pair is already marked, and marks the pair when
// record succeeds. It holds the lock while record runs, so concurrent first
// requests of one session record one event and a second request never passes
// before the first one's event is written. First accesses are rare (once per
// session and restaurant), so the wait is short and rare. A failed record
// leaves the pair unmarked: the next request tries again.
func (s *accessSet) once(session, restaurant uuid.UUID, expires, now time.Time, record func() error) error {
	k := accessKey{session, restaurant}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.seen[k]; ok {
		return nil
	}
	if err := record(); err != nil {
		return err
	}
	s.addLocked(k, expires, now)
	return nil
}

func (s *accessSet) addLocked(k accessKey, expires, now time.Time) {
	for key, exp := range s.seen {
		if !exp.After(now) {
			delete(s.seen, key)
		}
	}
	for len(s.seen) >= s.limit {
		var oldest accessKey
		var first time.Time
		for key, exp := range s.seen {
			if first.IsZero() || exp.Before(first) {
				oldest, first = key, exp
			}
		}
		delete(s.seen, oldest)
	}
	s.seen[k] = expires
}
