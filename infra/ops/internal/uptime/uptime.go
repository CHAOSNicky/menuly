// Package uptime is the 5-minute uptime check (D-92; doc 09 §5.5). For every
// pilot restaurant it requests the QR redirect and the public menu snapshot
// through CloudFront, checks the redirect target and the restaurant name,
// retries a failed restaurant once after 10 s, logs one line per restaurant
// and publishes the number of failing restaurants (UptimeFailingRestaurants).
package uptime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	cwtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/chaosnicky/menuly/infra/ops/internal/metrics"
)

// MetricName is the public-menu-down alarm's metric (alarm 1).
const MetricName = "UptimeFailingRestaurants"

const maxBody = 2 << 20 // a snapshot is ≤ 120 KB gzip (D-65); 2 MiB is generous

// Target is one entry of /menuly/<env>/uptime/targets.
type Target struct {
	RestaurantID string `json:"restaurant_id"`
	Slug         string `json:"slug"`
	QRCode       string `json:"qr_code"`
	ExpectedName string `json:"expected_name"`
}

// Config comes from the function's environment.
type Config struct {
	TargetsParam    string
	MetricNamespace string
	ApexHost        string // menuly.co.in or staging.menuly.co.in
	EnvDomain       string
	UserAgent       string
	RetryDelay      time.Duration
	Scheme          string // https; tests use http
}

// ParamGetter is the part of the SSM client the function uses.
type ParamGetter interface {
	GetParameter(ctx context.Context, in *ssm.GetParameterInput, opts ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

// Checker performs the HTTP checks.
type Checker struct {
	Cfg    Config
	Client *http.Client
}

// NewClient returns a client that never follows redirects, so the QR
// response itself is checked.
func NewClient() *http.Client {
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// reply is what a check needs from a response; the body is read and closed in get.
type reply struct {
	status   int
	location string
	body     []byte
}

func (c *Checker) get(ctx context.Context, rawURL string) (reply, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return reply{}, err
	}
	req.Header.Set("User-Agent", c.Cfg.UserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.Client.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	return reply{status: resp.StatusCode, location: resp.Header.Get("Location"), body: body}, err
}

// CheckOnce returns nil when the QR redirect and the menu snapshot are right.
func (c *Checker) CheckOnce(ctx context.Context, t Target) error {
	menuHost := t.Slug + "." + c.Cfg.EnvDomain

	qr, err := c.get(ctx, fmt.Sprintf("%s://%s/q/%s", c.Cfg.Scheme, c.Cfg.ApexHost, url.PathEscape(t.QRCode)))
	if err != nil {
		return fmt.Errorf("qr: %w", err)
	}
	if qr.status != http.StatusFound {
		return fmt.Errorf("qr: status %d, want 302", qr.status)
	}
	loc, err := url.Parse(qr.location)
	if err != nil || loc.Scheme != "https" || loc.Host != menuHost {
		return fmt.Errorf("qr: redirect to %q, want https://%s", qr.location, menuHost)
	}

	menu, err := c.get(ctx, fmt.Sprintf("%s://%s/api/public/menus/%s", c.Cfg.Scheme, menuHost, url.PathEscape(t.Slug)))
	if err != nil {
		return fmt.Errorf("menu: %w", err)
	}
	if menu.status != http.StatusOK {
		return fmt.Errorf("menu: status %d, want 200", menu.status)
	}
	var doc any
	if err := json.Unmarshal(menu.body, &doc); err != nil {
		return fmt.Errorf("menu: snapshot is not JSON: %w", err)
	}
	if !containsString(doc, t.ExpectedName) {
		return errors.New("menu: expected restaurant name not found in the snapshot")
	}
	return nil
}

// containsString reports whether any string value in the JSON document
// equals want (the snapshot schema is defined in T11; the check does not
// depend on its field names).
func containsString(v any, want string) bool {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x) == strings.TrimSpace(want)
	case []any:
		for _, e := range x {
			if containsString(e, want) {
				return true
			}
		}
	case map[string]any:
		for _, e := range x {
			if containsString(e, want) {
				return true
			}
		}
	}
	return false
}

// Result is one restaurant's outcome.
type Result struct {
	Target   Target
	OK       bool
	Reason   string
	Duration time.Duration
	Attempts int
}

// Check runs one restaurant with one retry.
func (c *Checker) Check(ctx context.Context, t Target) Result {
	start := time.Now()
	err := c.CheckOnce(ctx, t)
	attempts := 1
	if err != nil {
		select {
		case <-ctx.Done():
		case <-time.After(c.Cfg.RetryDelay):
			attempts = 2
			err = c.CheckOnce(ctx, t)
		}
	}
	r := Result{Target: t, OK: err == nil, Duration: time.Since(start), Attempts: attempts}
	if err != nil {
		r.Reason = err.Error()
	}
	return r
}

// CheckAll runs every target, at most 5 at a time.
func (c *Checker) CheckAll(ctx context.Context, targets []Target) []Result {
	results := make([]Result, len(targets))
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = c.Check(ctx, t)
		}()
	}
	wg.Wait()
	return results
}

// Run loads the targets, checks them, logs and publishes the failure count.
func Run(ctx context.Context, c *Checker, p ParamGetter, m metrics.Putter) error {
	out, err := p.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(c.Cfg.TargetsParam)})
	if err != nil {
		return fmt.Errorf("read targets: %w", err)
	}
	var targets []Target
	if err := json.Unmarshal([]byte(aws.ToString(out.Parameter.Value)), &targets); err != nil {
		return fmt.Errorf("parse targets: %w", err)
	}
	failing := 0
	for _, r := range c.CheckAll(ctx, targets) {
		status := "ok"
		if !r.OK {
			status = "fail"
			failing++
		}
		slog.Info("uptime", "restaurant_id", r.Target.RestaurantID, "slug", r.Target.Slug, "status", status,
			"reason", r.Reason, "attempts", r.Attempts, "duration_ms", r.Duration.Milliseconds())
	}
	return metrics.Put(ctx, m, c.Cfg.MetricNamespace, MetricName, float64(failing), cwtypes.StandardUnitCount, time.Now())
}
