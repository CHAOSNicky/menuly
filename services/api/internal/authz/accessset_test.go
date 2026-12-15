package authz

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

var setNow = time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)

func TestAccessSetRemembersUntilTheSessionExpires(t *testing.T) {
	s := newAccessSet(100)
	sess, rid := uuid.New(), uuid.New()
	if s.has(sess, rid) {
		t.Fatal("empty set has the pair")
	}
	s.add(sess, rid, setNow.Add(time.Hour), setNow)
	if !s.has(sess, rid) || s.has(sess, uuid.New()) || s.has(uuid.New(), rid) {
		t.Error("has is not exact")
	}
	// Adding after the session expired drops it: entries of expired sessions go.
	s.add(uuid.New(), uuid.New(), setNow.Add(3*time.Hour), setNow.Add(2*time.Hour))
	if s.has(sess, rid) {
		t.Error("an entry of an expired session stayed")
	}
}

func TestAccessSetIsBounded(t *testing.T) {
	const limit = 50
	s := newAccessSet(limit)
	for i := range 10 * limit {
		s.add(uuid.New(), uuid.New(), setNow.Add(time.Hour+time.Duration(i)*time.Second), setNow)
		if n := s.len(); n > limit {
			t.Fatalf("set holds %d entries, limit %d", n, limit)
		}
	}
	// The entry that expires last is kept; the oldest were dropped.
	sess, rid := uuid.New(), uuid.New()
	s.add(sess, rid, setNow.Add(100*time.Hour), setNow)
	if !s.has(sess, rid) {
		t.Error("the newest entry was dropped")
	}
}
