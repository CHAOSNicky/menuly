package probe

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const (
	oldNode = "0123456789ab"
	newNode = "ba9876543210"
)

// sim builds a probe log: one request per second from 0 to end-1; answer(k)
// returns the node (or "" for a failure) and the response time of request k.
type answer func(sent float64) (node string, rt float64)

func sim(t *testing.T, end int, t0 float64, ans answer, stopped bool) *Log {
	t.Helper()
	var evs []Event
	for k := range end {
		s := float64(k)
		evs = append(evs, Event{Type: EventSent, Seq: k + 1, At: s})
		node, rt := ans(s)
		e := Event{Type: EventDone, Seq: k + 1, Sent: s, At: s + rt}
		if node != "" {
			e.OK, e.Status, e.Node = true, 204, node
		} else {
			e.Status = 502
		}
		evs = append(evs, e)
	}
	if t0 >= 0 {
		evs = append(evs, Event{Type: EventMark, At: t0, Name: "t0"})
	}
	if stopped {
		evs = append(evs, Event{Type: EventStop, At: float64(end) + 3})
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	for _, e := range evs {
		if err := enc.Encode(e); err != nil {
			t.Fatal(err)
		}
	}
	l, err := Parse(&b)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// cutover: old node until oldUntil (send time), failures, then new node from newFrom.
func cutover(oldUntil, newFrom float64) answer {
	return func(s float64) (string, float64) {
		switch {
		case s <= oldUntil:
			return oldNode, 0.2
		case s >= newFrom:
			return newNode, 0.2
		default:
			return "", 0.5
		}
	}
}

func spec(m Mode) Spec { return DefaultSpec(m, []string{oldNode}, newNode) }

func TestPassMeasuresNcMinusLs(t *testing.T) {
	l := sim(t, 200, 70, cutover(72, 80), true)
	r := Evaluate(l, spec(ModeReplace))
	if r.Decision != Pass {
		t.Fatalf("decision %s: %s", r.Decision, r.Reason)
	}
	// L.s = 72, N.c = 80.2
	if *r.Interruption != 8.2 || r.L.Seq != 73 || r.N.Seq != 81 {
		t.Fatalf("interruption %v L %d N %d", *r.Interruption, r.L.Seq, r.N.Seq)
	}
}

func TestPendingUntilWindowComplete(t *testing.T) {
	l := sim(t, 120, 70, cutover(72, 80), false)
	if r := Evaluate(l, spec(ModeReplace)); r.Decision != Pending {
		t.Fatalf("decision %s: %s", r.Decision, r.Reason)
	}
	// The same log, stopped: the decision can never be made.
	l = sim(t, 120, 70, cutover(72, 80), true)
	if r := Evaluate(l, spec(ModeReplace)); r.Decision != Invalid {
		t.Fatalf("decision %s", r.Decision)
	}
}

func TestOverLimitFailsInDeployMode(t *testing.T) {
	l := sim(t, 200, 70, cutover(72, 110), true)
	r := Evaluate(l, spec(ModeDeploy))
	if r.Decision != Fail || *r.Interruption != 38.2 {
		t.Fatalf("decision %s interruption %v", r.Decision, r.Interruption)
	}
}

func TestEarlyFailAtBoundary(t *testing.T) {
	// L.s = 72; nothing from the new node by 102: fail at probe time 102
	// without waiting for the new node.
	l := sim(t, 103, 70, cutover(72, 1000), false)
	r := Evaluate(l, spec(ModeReplace))
	if r.Decision != Fail || !strings.Contains(r.Reason, "within 30 s") {
		t.Fatalf("decision %s: %s", r.Decision, r.Reason)
	}
	// One second earlier it is still pending.
	l = sim(t, 102, 70, cutover(72, 1000), false)
	l.Now = 101.9
	if r := Evaluate(l, spec(ModeReplace)); r.Decision != Pending {
		t.Fatalf("decision %s: %s", r.Decision, r.Reason)
	}
}

func TestFailureInWindowMovesN(t *testing.T) {
	ans := func(s float64) (string, float64) {
		switch {
		case s <= 72:
			return oldNode, 0.2
		case s == 80 || s >= 90:
			return newNode, 0.2
		default: // 81..89 fail: the success at 80 does not qualify
			return "", 0.5
		}
	}
	r := Evaluate(sim(t, 200, 70, ans, true), spec(ModeReplace))
	if r.Decision != Pass || r.N.Seq != 91 || len(r.Disqualified) != 1 || r.Disqualified[0] != 81 {
		t.Fatalf("decision %s N %+v disqualified %v", r.Decision, r.N, r.Disqualified)
	}
	if *r.Interruption != 18.2 {
		t.Fatalf("interruption %v", *r.Interruption)
	}
}

func TestOldNodeAfterNFails(t *testing.T) {
	ans := func(s float64) (string, float64) {
		switch {
		case s <= 72 || s == 150:
			return oldNode, 0.2
		case s >= 80:
			return newNode, 0.2
		default:
			return "", 0.5
		}
	}
	r := Evaluate(sim(t, 200, 70, ans, true), spec(ModeDeploy))
	if r.Decision != Fail {
		t.Fatalf("decision %s: %s", r.Decision, r.Reason)
	}
}

func TestOutOfOrderOldResponseSetsL(t *testing.T) {
	// Request sent at 79 reaches the old node and completes at 81.5, after
	// N (sent 80, completed 80.2): allowed, recorded, and it sets L.
	ans := func(s float64) (string, float64) {
		switch {
		case s <= 72:
			return oldNode, 0.2
		case s == 79:
			return oldNode, 2.5
		case s >= 80:
			return newNode, 0.2
		default:
			return "", 0.5
		}
	}
	r := Evaluate(sim(t, 200, 70, ans, true), spec(ModeReplace))
	if r.Decision != Pass || r.L.Seq != 80 || len(r.OutOfOrder) != 1 || *r.Interruption != 1.2 {
		t.Fatalf("decision %s L %+v ooo %v interruption %v", r.Decision, r.L, r.OutOfOrder, *r.Interruption)
	}
}

func TestInvalidRuns(t *testing.T) {
	// Baseline shorter than 60 s before T0.
	if r := Evaluate(sim(t, 200, 50, cutover(52, 60), true), spec(ModeReplace)); r.Decision != Invalid {
		t.Fatalf("short baseline: %s", r.Decision)
	}
	// A failure inside the baseline.
	ans := func(s float64) (string, float64) {
		if s == 30 {
			return "", 0.5
		}
		return cutover(72, 80)(s)
	}
	if r := Evaluate(sim(t, 200, 70, ans, true), spec(ModeReplace)); r.Decision != Invalid {
		t.Fatalf("baseline failure: %s", r.Decision)
	}
	// Send gap above 1.5 s.
	l := sim(t, 200, 70, cutover(72, 80), true)
	l.Requests = append(l.Requests[:100], l.Requests[102:]...)
	if r := Evaluate(l, spec(ModeReplace)); r.Decision != Invalid || !strings.Contains(r.Reason, "apart") {
		t.Fatalf("gap: %s %s", r.Decision, r.Reason)
	}
	// In-flight cap.
	l = sim(t, 200, 70, cutover(72, 80), true)
	l.Inflight = []int{5}
	if r := Evaluate(l, spec(ModeReplace)); r.Decision != Invalid {
		t.Fatalf("inflight: %s", r.Decision)
	}
	// No mark.
	if r := Evaluate(sim(t, 200, -1, cutover(72, 80), true), spec(ModeReplace)); r.Decision != Invalid {
		t.Fatalf("no mark: %s", r.Decision)
	}
}

func TestBaselineReady(t *testing.T) {
	l := sim(t, 70, -1, cutover(1000, 2000), false)
	if err := BaselineReady(l, spec(ModeReplace)); err != nil {
		t.Fatal(err)
	}
	l = sim(t, 50, -1, cutover(1000, 2000), false)
	if err := BaselineReady(l, spec(ModeReplace)); err == nil {
		t.Fatal("50 s is not a baseline")
	}
	ans := func(s float64) (string, float64) {
		if s == 40 {
			return "", 0.5
		}
		return oldNode, 0.2
	}
	if err := BaselineReady(sim(t, 70, -1, ans, false), spec(ModeReplace)); err == nil {
		t.Fatal("failure inside the baseline accepted")
	}
}

func TestParseIgnoresPartialLine(t *testing.T) {
	in := `{"t":"sent","seq":1,"at":0}` + "\n" + `{"t":"done","seq":1,"at":0.2,"s":0,"ok":true,"status":204,"node":"0123456789ab"}` + "\n" + `{"t":"sent","se`
	l, err := Parse(strings.NewReader(in))
	if err != nil || len(l.Requests) != 1 || !l.Requests[0].OK {
		t.Fatalf("%v %+v", err, l)
	}
}

func TestNodeID(t *testing.T) {
	id := NodeID("arn:aws:ecs:ap-south-1:123456789012:task/menuly-staging/0123456789abcdef0123456789abcdef")
	if !nodePattern.MatchString(id) {
		t.Fatalf("node id %q", id)
	}
}
