package httpx

import (
	"net"
	"net/http"
)

// LoopbackOnly answers 404 unless the request's Host is a loopback IP address
// (with or without a port). Internal endpoints that only a process on the
// instance may call, such as Caddy's on-demand TLS check, are wrapped in it,
// per route: a future Caddyfile that proxies such a path by mistake carries
// the visitor's public Host and gets a 404.
func LoopbackOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			writeProblem(w, r, Problem{Status: http.StatusNotFound, Code: "not_found"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
