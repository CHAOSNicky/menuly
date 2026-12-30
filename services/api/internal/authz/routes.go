package authz

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
)

// Access is the kind of check a route needs (doc 03 §6).
type Access int

// Access types. Every route declares one through Routes.Handle.
const (
	// Public is a pre-session route (login, reset, invitation accept). Unsafe
	// methods need the exact Origin and X-Menuly-CSRF: 1, since no session
	// token exists yet. It needs a Reason.
	Public Access = iota + 1
	// PreMFA accepts any session of the group, also one waiting for its second
	// factor (the TOTP and session endpoints). It needs a Reason.
	PreMFA
	// Session needs a session with the second factor completed where required.
	// It needs a Reason (why no capability applies to the route).
	Session
	// Restaurant is Session plus the restaurant {rid} (an active membership,
	// dashboard access not closed) and a restaurant capability. App group only.
	Restaurant
	// Internal is an internal session plus an internal capability. Admin
	// group only.
	Internal
	// InternalRestaurant is Internal plus the restaurant {rid}, reached
	// through app_internal_user_sees (D-08). Admin group only.
	InternalRestaurant
	// Loopback answers only requests whose Host is a loopback address. It
	// needs a Reason.
	Loopback
	// HostCheck answers only a loopback peer that carries a restaurant host
	// (<slug>.<domain>): Caddy's forward_auth on restaurant hosts sends the
	// visitor's Host. It needs a Reason and a table with a domain (WithDomain).
	HostCheck
	// Diner is a guest at a table: no sign-in, the restaurant comes from the
	// Host header. It needs a Reason and a table of NewDinerRoutes.
	Diner
	// PublicMenu is anyone reading the public menu of the restaurant host: no
	// sign-in, only GET, and the {slug} of the path must be the host's. The
	// handler reads through app_public only and decides by the restaurant's
	// status, so nothing filters the restaurant here. It needs a Reason and a
	// table of NewDinerRoutes.
	PublicMenu
	// PublicPage is anyone opening the first page of a restaurant host: no
	// sign-in, only GET, and the restaurant is that of the host alone. The
	// handler reads through app_public only and decides by the restaurant's
	// status. It needs a Reason.
	PublicPage
)

var accessNames = map[Access]string{
	Public: "Public", PreMFA: "PreMFA", Session: "Session", Restaurant: "Restaurant",
	Internal: "Internal", InternalRestaurant: "InternalRestaurant", Loopback: "Loopback", HostCheck: "HostCheck", Diner: "Diner",
	PublicMenu: "PublicMenu",
	PublicPage: "PublicPage",
}

func (a Access) String() string {
	if n, ok := accessNames[a]; ok {
		return n
	}
	return fmt.Sprintf("Access(%d)", int(a))
}

// Rule is the access rule of one route: a capability, or the recorded reason
// why the route is public, open to a session waiting for its second factor, or
// loopback only.
type Rule struct {
	Access     Access
	Capability Capability
	Reason     string
	// WhileReadOnly keeps a route of a restaurant open while its dashboard is
	// read-only: finishing what was open (D-04). It never starts anything.
	WhileReadOnly bool
}

// Routes is the route table of one group. Every route is declared with its
// rule; Mount and MountGroups put the table on a router.
type Routes struct {
	m       *Middleware
	domain  string // set by WithDomain; the HostCheck rule needs it
	entries []entry
	rules   map[string]Rule
	diner   *DinerConfig // set by NewDinerRoutes
}

type entry struct {
	method, pattern string
	h               *declared
}

// declared is a handler wrapped by the access middleware of its rule. Declared
// recognises it, so the completeness test can walk a router.
type declared struct {
	rule Rule
	h    http.Handler
}

func (d *declared) ServeHTTP(w http.ResponseWriter, r *http.Request) { d.h.ServeHTTP(w, r) }

// NewRoutes returns an empty table whose routes are checked by m. A nil m is a
// table of host-independent routes, which take only Public, Loopback and HostCheck rules.
func NewRoutes(m *Middleware) *Routes {
	return &Routes{m: m, rules: map[string]Rule{}}
}

// WithDomain sets the domain of the table's host-bound rules (HostCheck) and
// returns the table.
func (rs *Routes) WithDomain(domain string) *Routes {
	rs.domain = domain
	return rs
}

// Handle declares a route. It panics on a rule that is incomplete or does not
// fit the group (a programming error, found by any test that builds the
// table): Public, PreMFA, Session, Loopback and HostCheck need a Reason; Restaurant, Internal and
// InternalRestaurant need a known capability of their scope and nothing else
// takes one; a route on a restaurant has {rid} in its pattern.
func (rs *Routes) Handle(method, pattern string, rule Rule, h http.Handler) {
	if err := rs.check(method, rule, pattern); err != nil {
		panic(fmt.Sprintf("authz: %s %s: %v", method, pattern, err))
	}
	key := method + " " + pattern
	if _, dup := rs.rules[key]; dup {
		panic("authz: route declared twice: " + key)
	}
	rs.rules[key] = rule
	rs.entries = append(rs.entries, entry{method: method, pattern: pattern, h: &declared{rule: rule, h: rs.wrap(rule, h)}})
}

func (rs *Routes) check(method string, rule Rule, pattern string) error {
	var scope string
	var app identity.App
	if (rule.Access == Diner || rule.Access == PublicMenu || rule.Access == PublicPage) != (rs.diner != nil) {
		return fmt.Errorf("a %v rule does not belong to this table", rule.Access)
	}
	if rule.WhileReadOnly && (rule.Access != Restaurant || !unsafeMethod(method)) {
		return errors.New("WhileReadOnly is for an unsafe Restaurant route")
	}
	switch rule.Access {
	case Public, PreMFA, Session, Loopback, HostCheck, Diner, PublicMenu, PublicPage:
		if rule.Access == PublicPage && method != http.MethodGet {
			return fmt.Errorf("a %v rule is for a GET", rule.Access)
		}
		if rule.Access == PublicMenu && (method != http.MethodGet || !strings.Contains(pattern, "{slug}")) {
			return fmt.Errorf("a %v rule is for a GET with {slug} in the pattern", rule.Access)
		}
		if rule.Reason == "" {
			return fmt.Errorf("a %v rule needs a reason", rule.Access)
		}
		if rule.Access == HostCheck && rs.domain == "" {
			return fmt.Errorf("a %v rule needs a table with a domain", rule.Access)
		}
	case Restaurant:
		scope, app = ScopeRestaurant, identity.AppRestaurant
	case Internal, InternalRestaurant:
		scope, app = ScopeInternal, identity.AppAdmin
	default:
		return fmt.Errorf("unknown access type %v", rule.Access)
	}
	if rs.m == nil && rule.Access != Public && rule.Access != Loopback && rule.Access != HostCheck && rule.Access != Diner && rule.Access != PublicMenu && rule.Access != PublicPage {
		return fmt.Errorf("a %v rule needs a group's access middleware", rule.Access)
	}
	if scope == "" {
		if rule.Capability != "" {
			return fmt.Errorf("a %v rule takes no capability", rule.Access)
		}
		return nil
	}
	if rs.m.cfg.App != app {
		return fmt.Errorf("a %v rule belongs to the %s group", rule.Access, app)
	}
	i := slices.IndexFunc(registry, func(c CapabilityInfo) bool { return c.Name == rule.Capability })
	if i < 0 {
		return fmt.Errorf("a %v rule needs a registered capability, not %q", rule.Access, rule.Capability)
	}
	if registry[i].Scope != scope {
		return fmt.Errorf("a %v rule needs a capability of scope %s", rule.Access, scope)
	}
	if (rule.Access == Restaurant || rule.Access == InternalRestaurant) && !strings.Contains(pattern, "{rid}") {
		return fmt.Errorf("a %v rule needs {rid} in the pattern", rule.Access)
	}
	return nil
}

// Rules returns a copy of the table, keyed "METHOD pattern".
func (rs *Routes) Rules() map[string]Rule {
	if rs == nil {
		return map[string]Rule{}
	}
	return maps.Clone(rs.rules)
}

// Mount puts host-independent routes on r, each under its method.
func (rs *Routes) Mount(r chi.Router) {
	for _, e := range rs.entries {
		r.Method(e.method, e.pattern, e.h)
	}
}

// MountGroups puts the group tables on r. A path is registered once for all
// methods; at request time the Host header picks the group, and a path the
// group does not have is a 404, the same as an unknown path, whatever the
// method, so one group never learns another's routes. A path the group has
// under another method is a 405.
func MountGroups(r chi.Router, domain string, groups map[httpx.Group]*Routes) {
	byPattern := map[string]*groupDispatch{}
	var patterns []string
	for g, rs := range groups {
		if rs == nil {
			continue
		}
		for _, e := range rs.entries {
			d, ok := byPattern[e.pattern]
			if !ok {
				d = &groupDispatch{domain: domain, handlers: map[httpx.Group]map[string]http.Handler{}}
				byPattern[e.pattern] = d
				patterns = append(patterns, e.pattern)
			}
			if d.handlers[g] == nil {
				d.handlers[g] = map[string]http.Handler{}
			}
			d.handlers[g][e.method] = e.h
		}
	}
	slices.Sort(patterns)
	for _, p := range patterns {
		r.Handle(p, byPattern[p])
	}
}

type groupDispatch struct {
	domain   string
	handlers map[httpx.Group]map[string]http.Handler
}

func (d *groupDispatch) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g, ok := httpx.RequestGroup(r, d.domain)
	methods := d.handlers[g]
	if !ok || methods == nil {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return
	}
	// HEAD on a GET route answers 405 on purpose: no route declares HEAD, so
	// none is served without its access rule.
	h := methods[r.Method]
	if h == nil {
		httpx.WriteStatus(w, r, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	h.ServeHTTP(w, r)
}

// Declared reports whether h was declared through Routes (a route of Mount or
// MountGroups). The completeness test walks the mounted router with it.
func Declared(h http.Handler) bool {
	switch h.(type) {
	case *declared, *groupDispatch:
		return true
	}
	return false
}
