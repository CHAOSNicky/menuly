package authz

import (
	"errors"
	"sync"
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

func TestAccessSetOnceDoesNotBlockOtherKeysWhileRecording(t *testing.T) {
	s := newAccessSet(100)
	slowSess, slowRid, fastSess, fastRid := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- s.once(slowSess, slowRid, setNow.Add(time.Hour), setNow, func() error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started
	fast := make(chan error, 1)
	go func() {
		fast <- s.once(fastSess, fastRid, setNow.Add(time.Hour), setNow, func() error { return nil })
	}()
	select {
	case err := <-fast:
		if err != nil {
			t.Fatalf("once for another key: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a slow record for one key blocked once for another key")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !s.has(slowSess, slowRid) || !s.has(fastSess, fastRid) {
		t.Error("a successful record did not mark its pair")
	}
}

func TestAccessSetOnceRecordsOnceForConcurrentSameKey(t *testing.T) {
	s := newAccessSet(100)
	sess, rid := uuid.New(), uuid.New()
	var mu sync.Mutex
	calls := 0
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.once(sess, rid, setNow.Add(time.Hour), setNow, func() error {
				mu.Lock()
				calls++
				mu.Unlock()
				time.Sleep(20 * time.Millisecond)
				return nil
			})
		}()
	}
	wg.Wait()
	if calls != 1 {
		t.Errorf("record ran %d times for one pair, want 1", calls)
	}
}

func TestAccessSetOnceFailedRecordDoesNotMark(t *testing.T) {
	s := newAccessSet(100)
	sess, rid := uuid.New(), uuid.New()
	boom := errors.New("boom")
	if err := s.once(sess, rid, setNow.Add(time.Hour), setNow, func() error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("once = %v, want the record error", err)
	}
	if s.has(sess, rid) {
		t.Fatal("a failed record marked the pair")
	}
	if err := s.once(sess, rid, setNow.Add(time.Hour), setNow, func() error { return nil }); err != nil || !s.has(sess, rid) {
		t.Fatalf("retry after a failure: err %v, marked %v", err, s.has(sess, rid))
	}
}
