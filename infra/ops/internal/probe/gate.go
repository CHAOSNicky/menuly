package probe

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
)

// Mode selects the rules of design §3.8.2 (replace) or §3.9 (deploy).
type Mode string

const (
	// ModeReplace is a planned replacement. Early-fail boundary at L.s + Limit.
	ModeReplace Mode = "replace"
	// ModeDeploy is a deploy or rollback deploy. No early fail; measured to the end.
	ModeDeploy Mode = "deploy"
)

// Decisions.
const (
	Pending = "pending"
	Pass    = "pass"
	Fail    = "fail"
	Invalid = "invalid"
)

// Request is one probe request assembled from its sent and done events.
type Request struct {
	Seq       int     `json:"seq"`
	Sent      float64 `json:"sent"`
	Done      bool    `json:"done"`
	Completed float64 `json:"completed,omitempty"`
	OK        bool    `json:"ok"`
	Status    int     `json:"status,omitempty"`
	Node      string  `json:"node,omitempty"`
	Err       string  `json:"err,omitempty"`
}

// Mark is a cutover moment on the probe clock.
type Mark struct {
	Name string  `json:"name"`
	At   float64 `json:"at"`
}

// Log is a parsed probe log.
type Log struct {
	Requests []*Request // in send order
	Marks    []Mark
	Inflight []int // sequence numbers skipped because MaxInFlight were in flight
	Stopped  bool
	Now      float64 // latest event time: the probe clock as far as the log shows it
}

// Parse reads a probe log. A final line without a newline (still being
// written) is ignored.
func Parse(r io.Reader) (*Log, error) {
	l := &Log{}
	bySeq := map[int]*Request{}
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var e Event
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, fmt.Errorf("probe log: %w", err)
		}
		l.Now = max(l.Now, e.At)
		switch e.Type {
		case EventSent:
			req := &Request{Seq: e.Seq, Sent: e.At}
			bySeq[e.Seq] = req
			l.Requests = append(l.Requests, req)
		case EventDone:
			req, ok := bySeq[e.Seq]
			if !ok {
				return nil, fmt.Errorf("probe log: done without sent for request %d", e.Seq)
			}
			req.Done, req.Completed, req.OK, req.Status, req.Node, req.Err = true, e.At, e.OK, e.Status, e.Node, e.Err
		case EventMark:
			l.Marks = append(l.Marks, Mark{Name: e.Name, At: e.At})
		case EventInvalid:
			l.Inflight = append(l.Inflight, e.Seq)
		case EventStop:
			l.Stopped = true
		}
	}
	slices.SortFunc(l.Requests, func(a, b *Request) int { return a.Seq - b.Seq })
	return l, nil
}

// Spec of one evaluation.
type Spec struct {
	Mode Mode
	Old  []string // node IDs of the old api task(s)
	New  string   // node ID of the new api task
	Mark int      // 1-based index of the cutover mark (T0)

	Limit    float64 // 30 s (D-82)
	Window   float64 // 60 s stability window
	Baseline float64 // 60 s of old-node successes before T0
	Timeout  float64 // 3 s request timeout
	MaxGap   float64 // 1.5 s between consecutive send times
}

// DefaultSpec has the values of design §3.8.2.
func DefaultSpec(mode Mode, old []string, newNode string) Spec {
	return Spec{Mode: mode, Old: old, New: newNode, Mark: 1, Limit: 30, Window: 60, Baseline: 60, Timeout: 3, MaxGap: 1.5}
}

// Result of an evaluation. Interruption = N.c - L.s.
type Result struct {
	Decision     string   `json:"decision"`
	Reason       string   `json:"reason,omitempty"`
	Mode         Mode     `json:"mode"`
	T0           float64  `json:"t0,omitempty"`
	Interruption *float64 `json:"interruption_s,omitempty"`
	L            *Request `json:"l,omitempty"`
	N            *Request `json:"n,omitempty"`
	// Old-node successes sent before N that completed after N (in flight across the move).
	OutOfOrder []int `json:"out_of_order,omitempty"`
	// New-node successes before N that a failure within their window disqualified.
	Disqualified []int   `json:"disqualified,omitempty"`
	Requests     int     `json:"requests"`
	Failures     int     `json:"failures"`
	Now          float64 `json:"now"`
}

func (s Spec) isOld(node string) bool { return slices.Contains(s.Old, node) }

// Evaluate applies the rules to the log as far as it goes. It returns
// Pending while the decision depends on events not yet written.
func Evaluate(l *Log, s Spec) Result {
	r := Result{Decision: Pending, Mode: s.Mode, Now: l.Now, Requests: len(l.Requests)}
	for _, q := range l.Requests {
		if q.Done && !q.OK {
			r.Failures++
		}
	}
	stopped := func(reason string) Result {
		if l.Stopped {
			r.Decision, r.Reason = Invalid, reason
		}
		return r
	}

	// Invalid measurement: the runner fell behind or hit the in-flight cap.
	if len(l.Inflight) > 0 {
		r.Decision, r.Reason = Invalid, fmt.Sprintf("request %d not sent: in-flight cap reached", l.Inflight[0])
		return r
	}
	for i := 1; i < len(l.Requests); i++ {
		if gap := l.Requests[i].Sent - l.Requests[i-1].Sent; gap > s.MaxGap {
			r.Decision, r.Reason = Invalid, fmt.Sprintf("send times of requests %d and %d are %.3f s apart", l.Requests[i-1].Seq, l.Requests[i].Seq, gap)
			return r
		}
	}

	if len(l.Marks) < s.Mark {
		return stopped("no cutover mark")
	}
	t0 := l.Marks[s.Mark-1].At
	r.T0 = t0

	// Baseline: 60 s of old-node successes completed before T0.
	if len(l.Requests) == 0 || l.Requests[0].Sent > t0-s.Baseline+1 {
		r.Decision, r.Reason = Invalid, "baseline of 60 s before the cutover is incomplete"
		return r
	}
	for _, q := range l.Requests {
		if q.Sent >= t0-s.Baseline && q.Sent <= t0-s.Timeout && (!q.Done || !q.OK || !s.isOld(q.Node)) {
			r.Decision, r.Reason = Invalid, fmt.Sprintf("baseline request %d was not an old-node success", q.Seq)
			return r
		}
	}

	// L: the old-node success with the latest send time.
	var last *Request
	for _, q := range l.Requests {
		if q.Done && q.OK && s.isOld(q.Node) && (last == nil || q.Sent > last.Sent) {
			last = q
		}
	}
	r.L = last // never nil: the baseline holds old-node successes

	// N: the first new-node success in send order whose following window
	// holds only new-node successes.
	var n *Request
	nFinal := false
	var earlyCandidate bool
	boundary := last.Sent + s.Limit
	for i, q := range l.Requests {
		if !q.Done || !q.OK || q.Node != s.New {
			continue
		}
		disq, complete := false, true
		for _, w := range l.Requests[i+1:] {
			if w.Sent > q.Sent+s.Window {
				break
			}
			if !w.Done {
				complete = false
				continue
			}
			if !w.OK || w.Node != s.New {
				disq = true
				break
			}
		}
		if disq {
			r.Disqualified = append(r.Disqualified, q.Seq)
			continue
		}
		// The window is complete only when the schedule has passed its end and
		// no earlier request is still in flight (it could become N instead).
		passed := len(l.Requests) > 0 && l.Requests[len(l.Requests)-1].Sent > q.Sent+s.Window
		for _, e := range l.Requests[:i] {
			if !e.Done {
				complete = false
			}
		}
		if q.Completed <= boundary {
			earlyCandidate = true
		}
		n, nFinal = q, complete && passed
		break
	}

	// Early fail (replacement only): no qualifying new-node success completed
	// by L.s + Limit.
	if s.Mode == ModeReplace && l.Now >= boundary && !earlyCandidate {
		r.Decision, r.Reason = Fail, fmt.Sprintf("no new-node success completed within %.0f s of the last old-node success", s.Limit)
		return r
	}
	if n == nil || !nFinal {
		return stopped("probe stopped before the decision")
	}
	r.N = n

	for _, q := range l.Requests {
		if q.Done && q.OK && s.isOld(q.Node) {
			if q.Sent > n.Sent {
				r.Decision, r.Reason = Fail, fmt.Sprintf("old node answered request %d, sent after N", q.Seq)
				return r
			}
			if q.Completed > n.Completed {
				r.OutOfOrder = append(r.OutOfOrder, q.Seq)
			}
		}
	}
	d := round(n.Completed - last.Sent)
	r.Interruption = &d
	if d > s.Limit {
		r.Decision, r.Reason = Fail, fmt.Sprintf("interruption %.3f s exceeds %.0f s", d, s.Limit)
		return r
	}
	r.Decision = Pass
	return r
}

// BaselineReady reports whether the last Baseline seconds before the log's
// current time hold only old-node successes (checked before the cutover, so
// that it is not attempted on a failing baseline).
func BaselineReady(l *Log, s Spec) error {
	if len(l.Inflight) > 0 {
		return fmt.Errorf("request %d not sent: in-flight cap reached", l.Inflight[0])
	}
	end := l.Now - s.Timeout
	if len(l.Requests) == 0 || l.Requests[0].Sent > end-s.Baseline+1 {
		return fmt.Errorf("probe has run for less than %.0f s", s.Baseline+s.Timeout)
	}
	for i, q := range l.Requests {
		if i > 0 && q.Sent-l.Requests[i-1].Sent > s.MaxGap {
			return fmt.Errorf("send gap before request %d", q.Seq)
		}
		if q.Sent < end-s.Baseline || q.Sent > end {
			continue
		}
		if !q.Done || !q.OK || !s.isOld(q.Node) {
			return fmt.Errorf("request %d (sent %.3f s) was not an old-node success: status %d node %q %s", q.Seq, q.Sent, q.Status, q.Node, q.Err)
		}
	}
	return nil
}
