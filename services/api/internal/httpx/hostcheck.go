package httpx

import (
	"net/http"
	"net/netip"
)

// HostCheckOnly answers 404 unless the TCP peer is a loopback address and the
// Host is a restaurant host of domain (<slug>.<domain>, any port). Caddy's
// forward_auth calls the host check from the instance with the visitor's
// Host, so the Loopback guard (which wants a loopback Host) cannot serve it.
// The peer is r.RemoteAddr, never a forwarded address: a visitor cannot make
// a public peer a loopback one. Both refusals are the 404 of an unknown path.
func HostCheckOnly(domain string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !peerIsLoopback(r.RemoteAddr) {
			writeProblem(w, r, Problem{Status: http.StatusNotFound, Code: "not_found"})
			return
		}
		if g, ok := GroupOf(r.Host, domain); !ok || g != GroupRestaurantHost {
			writeProblem(w, r, Problem{Status: http.StatusNotFound, Code: "not_found"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func peerIsLoopback(remote string) bool {
	if ap, err := netip.ParseAddrPort(remote); err == nil {
		return ap.Addr().Unmap().IsLoopback()
	}
	if a, err := netip.ParseAddr(remote); err == nil {
		return a.Unmap().IsLoopback()
	}
	return false
}
