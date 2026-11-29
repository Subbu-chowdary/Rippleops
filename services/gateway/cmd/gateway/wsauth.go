package main

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

const liveWSPath = "/api/live/ws"

// wsAuth lets a browser authenticate the Live audio WebSocket. Browsers cannot set headers on a WebSocket,
// so the console sends credentials as extra subprotocols next to the real one:
//
//	new WebSocket(url, ["rippleops.live.v1", "auth.<jwt>", "key.<api key>"])
//
// They are moved into the Authorization and X-API-Key headers (so the normal edge checks apply) and
// removed from Sec-WebSocket-Protocol before the request is proxied, keeping tokens out of URLs and logs.
// The Origin must be allow-listed or share the request's hostname.
func wsAuth(allowedOrigins []string, next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range allowedOrigins {
		allowed[strings.TrimSpace(o)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != liveWSPath || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			next.ServeHTTP(w, r)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && !allowed[o] && !sameHost(o, r.Host) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		var keep []string
		for _, line := range r.Header.Values("Sec-WebSocket-Protocol") {
			for _, p := range strings.Split(line, ",") {
				p = strings.TrimSpace(p)
				switch {
				case strings.HasPrefix(p, "auth."):
					r.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(p, "auth."))
				case strings.HasPrefix(p, "key."):
					r.Header.Set("X-API-Key", strings.TrimPrefix(p, "key."))
				case p != "":
					keep = append(keep, p)
				}
			}
		}
		r.Header.Del("Sec-WebSocket-Protocol")
		if len(keep) > 0 {
			r.Header.Set("Sec-WebSocket-Protocol", strings.Join(keep, ", "))
		}
		next.ServeHTTP(w, r)
	})
}

// sameHost reports whether the Origin's hostname equals the request's hostname (ports ignored).
func sameHost(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return false
	}
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	return strings.EqualFold(u.Hostname(), h)
}
