// Package probe is the independent probe of design §3.8.2 and §3.9. It runs
// on the GitHub-hosted runner, outside AWS, and sends one request per second
// to app.<env domain>/api/ping through CloudFront on a fixed schedule:
//
//   - request k is sent at start + k-1 intervals, whether or not earlier
//     requests have finished; at most MaxInFlight requests are in flight;
//   - every request opens its own connection (no keep-alive, no HTTP/2);
//   - a request is a success only if a 204 with a valid X-Menuly-Node header
//     arrives within Timeout of its send time; anything else is a failure.
//
// Every event is written as one JSON line, stamped from one monotonic clock
// (seconds since the probe started). A mark (SIGUSR1 in opsctl) records the
// moment of a cutover. Evaluate (gate.go) reads the same lines.
package probe

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"
)

// Event types.
const (
	EventSent    = "sent"
	EventDone    = "done"
	EventMark    = "mark"
	EventInvalid = "invalid"
	EventStop    = "stop"
)

// NodeHeader identifies the API task that answered (design §3.8.2).
const NodeHeader = "X-Menuly-Node"

var nodePattern = regexp.MustCompile(`^[0-9a-f]{12}$`)

// Event is one line of the probe log. At is the event time in seconds on the
// probe's monotonic clock; for a done event it is the completion time and
// Sent repeats the send time.
type Event struct {
	Type   string  `json:"t"`
	Seq    int     `json:"seq,omitempty"`
	At     float64 `json:"at"`
	Sent   float64 `json:"s,omitempty"`
	OK     bool    `json:"ok,omitempty"`
	Status int     `json:"status,omitempty"`
	Node   string  `json:"node,omitempty"`
	Err    string  `json:"err,omitempty"`
	Name   string  `json:"name,omitempty"`
}

// NodeID is the value of X-Menuly-Node for a task: the first 12 hex
// characters of SHA-256 of the task ARN.
func NodeID(taskARN string) string {
	sum := sha256.Sum256([]byte(taskARN))
	return hex.EncodeToString(sum[:])[:12]
}

// Config of one probe run.
type Config struct {
	URL         string
	Interval    time.Duration // 1 s
	Timeout     time.Duration // 3 s
	MaxInFlight int           // 4
	Out         io.Writer
	// Client may replace the per-request client (tests). Nil: a new
	// connection per request as described above.
	Client func() *http.Client
}

// Defaults of design §3.8.2.
func Defaults(url string, out io.Writer) Config {
	return Config{URL: url, Interval: time.Second, Timeout: 3 * time.Second, MaxInFlight: 4, Out: out}
}

func newClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Run probes until ctx is cancelled, then waits for requests in flight and
// writes a stop event. A value received on marks writes a mark event.
func Run(ctx context.Context, cfg Config, marks <-chan string) error {
	start := time.Now()
	since := func() float64 { return round(time.Since(start).Seconds()) }
	client := cfg.Client
	if client == nil {
		client = newClient
	}

	events := make(chan Event, 64)
	written := make(chan error, 1)
	go func() {
		enc := json.NewEncoder(cfg.Out)
		var werr error
		for e := range events {
			if err := enc.Encode(e); err != nil && werr == nil {
				werr = err
			}
		}
		written <- werr
	}()

	sem := make(chan struct{}, cfg.MaxInFlight)
	var wg sync.WaitGroup
	timer := time.NewTimer(0)
	defer timer.Stop()
loop:
	for seq := 1; ; seq++ {
		target := start.Add(time.Duration(seq-1) * cfg.Interval)
		timer.Reset(time.Until(target))
	wait:
		for {
			select {
			case <-ctx.Done():
				break loop
			case name := <-marks:
				events <- Event{Type: EventMark, At: since(), Name: name}
			case <-timer.C:
				break wait
			}
		}
		select {
		case sem <- struct{}{}:
		default:
			events <- Event{Type: EventInvalid, Seq: seq, At: since(), Name: "inflight"}
			continue
		}
		sent := since()
		events <- Event{Type: EventSent, Seq: seq, At: sent}
		wg.Add(1)
		go func(seq int, sent float64, sentAt time.Time) {
			defer wg.Done()
			defer func() { <-sem }()
			e := request(client(), cfg, sentAt)
			e.Type, e.Seq, e.Sent, e.At = EventDone, seq, sent, since()
			events <- e
		}(seq, sent, time.Now())
	}
	wg.Wait()
	events <- Event{Type: EventStop, At: since()}
	close(events)
	return <-written
}

// request sends one GET and classifies the answer. The timeout covers DNS,
// connect, TLS and the whole response.
func request(c *http.Client, cfg Config, sentAt time.Time) Event {
	ctx, cancel := context.WithDeadline(context.Background(), sentAt.Add(cfg.Timeout))
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL, nil)
	if err != nil {
		return Event{Err: err.Error()}
	}
	req.Header.Set("User-Agent", "menuly-probe")
	resp, err := c.Do(req)
	if err != nil {
		return Event{Err: err.Error()}
	}
	_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	cerr := resp.Body.Close()
	e := Event{Status: resp.StatusCode, Node: resp.Header.Get(NodeHeader)}
	switch {
	case err != nil:
		e.Err = err.Error()
	case cerr != nil:
		e.Err = cerr.Error()
	case time.Since(sentAt) > cfg.Timeout:
		e.Err = "response after the timeout"
	case resp.StatusCode != http.StatusNoContent:
	case !nodePattern.MatchString(e.Node):
		e.Err = "missing or malformed " + NodeHeader
	default:
		e.OK = true
	}
	return e
}

func round(s float64) float64 { return float64(int64(s*1000+0.5)) / 1000 }
