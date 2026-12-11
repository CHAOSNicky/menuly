package probe

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func TestRunClassifiesAnswersAndMarks(t *testing.T) {
	var mu sync.Mutex
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		n++
		k := n
		mu.Unlock()
		switch k {
		case 1:
			w.Header().Set(NodeHeader, oldNode)
			w.WriteHeader(http.StatusNoContent)
		case 2:
			w.Header().Set(NodeHeader, oldNode)
			w.WriteHeader(http.StatusServiceUnavailable)
		case 3:
			w.WriteHeader(http.StatusNoContent) // no node header
		default:
			time.Sleep(150 * time.Millisecond) // beyond the timeout
		}
	}))
	defer srv.Close()

	out := &syncBuffer{}
	cfg := Config{URL: srv.URL, Interval: 50 * time.Millisecond, Timeout: 100 * time.Millisecond, MaxInFlight: 4, Out: out}
	ctx, cancel := context.WithTimeout(context.Background(), 210*time.Millisecond)
	defer cancel()
	marks := make(chan string, 1)
	marks <- "t0"
	if err := Run(ctx, cfg, marks); err != nil {
		t.Fatal(err)
	}
	l, err := Parse(bytes.NewReader(out.b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !l.Stopped || len(l.Marks) != 1 || len(l.Requests) < 4 {
		t.Fatalf("stopped %v marks %v requests %d", l.Stopped, l.Marks, len(l.Requests))
	}
	for _, q := range l.Requests {
		if !q.Done {
			t.Fatalf("request %d not completed before stop", q.Seq)
		}
	}
	if r := l.Requests[0]; !r.OK || r.Node != oldNode {
		t.Fatalf("request 1: %+v", r)
	}
	if r := l.Requests[1]; r.OK || r.Status != 503 {
		t.Fatalf("request 2: %+v", r)
	}
	if r := l.Requests[2]; r.OK || r.Err == "" {
		t.Fatalf("request 3: %+v", r)
	}
	if r := l.Requests[3]; r.OK || r.Err == "" {
		t.Fatalf("request 4: %+v", r)
	}
}
