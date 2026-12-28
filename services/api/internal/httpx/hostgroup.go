package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
)

// Group is the route group of a request, chosen by its Host header (doc 03 §4
// item 3d). Each group has its own routes; a path of another group is a 404.
type Group string

// Route groups.
const (
	GroupApp            Group = "app"             // app.<domain>: the restaurant dashboard
	GroupAdmin          Group = "admin"           // admin.<domain>: the internal dashboard
	GroupRestaurantHost Group = "restaurant_host" // <slug>.<domain>: a public menu
	GroupApex           Group = "apex"            // <domain>: the website and QR links
	GroupLoopback       Group = "loopback"        // a loopback IP: processes on the instance
)

// hostSlugPattern and the length bounds are the D-02 slug rule, the same as
// tenancy.ParseRestaurantHost (a test checks they agree; tenancy imports this
// package, so it cannot be called from here).
var hostSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

const (
	minHostSlugLen = 3
	maxHostSlugLen = 40
	maxGroupHost   = 253 + len(":65535") + len(".")
)

// GroupOf returns the group of a Host header value. It lower-cases the host and
// strips a port and one trailing dot. Nested labels, IP addresses other than
// loopback, invalid slugs and hosts outside domain are not in any group.
func GroupOf(host, domain string) (Group, bool) {
	if host == "" || len(host) > maxGroupHost {
		return "", false
	}
	// ASCII only, before lower-casing: strings.ToLower folds some non-ASCII
	// characters into ASCII ones (the Kelvin sign into "k").
	for i := 0; i < len(host); i++ {
		if host[i] >= 0x80 {
			return "", false
		}
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else if len(host) > 2 && host[0] == '[' && host[len(host)-1] == ']' {
		host = host[1 : len(host)-1] // a bracketed IPv6 literal without a port
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.IsLoopback() {
			return GroupLoopback, true
		}
		return "", false
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	domain = strings.TrimSuffix(strings.ToLower(domain), ".")
	if domain == "" {
		return "", false
	}
	if host == domain {
		return GroupApex, true
	}
	label, found := strings.CutSuffix(host, "."+domain)
	if !found || label == "" || strings.Contains(label, ".") {
		return "", false
	}
	switch label {
	case "app":
		return GroupApp, true
	case "admin":
		return GroupAdmin, true
	}
	if len(label) < minHostSlugLen || len(label) > maxHostSlugLen || !hostSlugPattern.MatchString(label) {
		return "", false
	}
	return GroupRestaurantHost, true
}

// RestaurantSlug is the slug of a restaurant host, or false for any other
// host.
func RestaurantSlug(host, domain string) (string, bool) {
	if g, ok := GroupOf(host, domain); !ok || g != GroupRestaurantHost {
		return "", false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	slug, _, _ := strings.Cut(strings.ToLower(host), ".")
	return slug, true
}

// RequestGroup is GroupOf of the request's Host header. Forwarding headers such
// as X-Forwarded-Host are never read: Caddy forwards the original Host.
func RequestGroup(r *http.Request, domain string) (Group, bool) {
	return GroupOf(r.Host, domain)
}

// Origin is the exact browser origin of a dashboard or apex group,
// https://<host>[:port]; port is the local development port (empty in
// production). Groups without a single origin return "".
func Origin(group Group, domain, port string) string {
	var host string
	switch group {
	case GroupApp:
		host = "app." + domain
	case GroupAdmin:
		host = "admin." + domain
	case GroupApex:
		host = domain
	default:
		return ""
	}
	if port != "" {
		host += ":" + port
	}
	return "https://" + host
}
