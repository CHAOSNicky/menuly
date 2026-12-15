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
	// inflight holds a channel per pair whose event is being recorded; it is
	// closed when the record ends.
	inflight map[accessKey]chan struct{}
}

func newAccessSet(limit int) *accessSet {
	return &accessSet{limit: limit, seen: map[accessKey]time.Time{}, inflight: map[accessKey]chan struct{}{}}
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
// record succeeds. Concurrent first requests of one pair record one event and
// a second request never passes before the first one's event is written: the
// first caller records, the others wait for it. The mutex is held only to
// check and to mark, never while record runs, so a slow database write for
// one pair does not stall the access check of any other pair. A failed record
// leaves the pair unmarked and fails only its own request; a waiting request
// then tries again itself.
func (s *accessSet) once(session, restaurant uuid.UUID, expires, now time.Time, record func() error) error {
	k := accessKey{session, restaurant}
	for {
		s.mu.Lock()
		if _, ok := s.seen[k]; ok {
			s.mu.Unlock()
			return nil
		}
		if f, ok := s.inflight[k]; ok {
			s.mu.Unlock()
			<-f // the leader finished (marked or failed): look again
			continue
		}
		f := make(chan struct{})
		s.inflight[k] = f
		s.mu.Unlock()

		return s.lead(k, f, expires, now, record)
	}
}

// lead runs record for the leader of k and, however it ends (a panic too),
// clears the in-flight entry and wakes the waiters.
func (s *accessSet) lead(k accessKey, f chan struct{}, expires, now time.Time, record func() error) (err error) {
	ok := false
	defer func() {
		s.mu.Lock()
		delete(s.inflight, k)
		if ok && err == nil {
			s.addLocked(k, expires, now)
		}
		s.mu.Unlock()
		close(f)
	}()
	err = record()
	ok = true
	return err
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
