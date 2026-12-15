package httpx

import (
	"net/http"
	"net/netip"
	"strings"
)

// ClientIP returns the caller's address. When the peer is loopback (Caddy on
// the instance), it is the single value of X-Forwarded-For, which Caddy
// replaces rather than appends to; a missing, repeated, multi-valued or
// unparsable header falls back to the peer. Any other peer's header is
// ignored. The result is always a valid address: an unparsable peer gives the
// unspecified address "::", so callers that hash it never see the zero value.
func ClientIP(r *http.Request) netip.Addr {
	peer := peerAddr(r.RemoteAddr)
	if !peer.IsLoopback() {
		return peer
	}
	values := r.Header.Values("X-Forwarded-For")
	if len(values) != 1 || strings.Contains(values[0], ",") {
		return peer
	}
	fwd, err := netip.ParseAddr(strings.TrimSpace(values[0]))
	if err != nil {
		return peer
	}
	return fwd.Unmap().WithZone("")
}

func peerAddr(remote string) netip.Addr {
	if ap, err := netip.ParseAddrPort(remote); err == nil {
		return ap.Addr().Unmap().WithZone("")
	}
	if a, err := netip.ParseAddr(remote); err == nil {
		return a.Unmap().WithZone("")
	}
	return netip.IPv6Unspecified()
}
