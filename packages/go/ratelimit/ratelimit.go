// Package ratelimit is a small token-bucket limiter keyed by a string (an address, a user, an email).
// It is in memory and per process: with several gateway instances each enforces its own limit.
package ratelimit

import (
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type bucket struct {
	tokens float64
	last   time.Time
}

type Limiter struct {
	rate    float64 // tokens added per second
	burst   float64 // bucket size: how many requests may arrive at once
	maxKeys int

	mu      sync.Mutex
	buckets map[string]*bucket
}

// New returns a limiter that allows `perMinute` requests per minute per key, with up to `burst` at once.
func New(perMinute float64, burst int) *Limiter {
	if burst < 1 {
		burst = 1
	}
	return &Limiter{rate: perMinute / 60, burst: float64(burst), maxKeys: 100_000, buckets: map[string]*bucket{}}
}

// Allow takes one token for key. When it refuses it says how long until a token is available.
func (l *Limiter) Allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	if !ok {
		l.makeRoom(now)
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	if el := now.Sub(b.last).Seconds(); el > 0 {
		b.tokens = math.Min(l.burst, b.tokens+el*l.rate)
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	if l.rate <= 0 {
		return false, time.Hour
	}
	return false, time.Duration(math.Ceil((1-b.tokens)/l.rate)) * time.Second
}

// makeRoom keeps memory bounded: buckets that have refilled completely (an idle key) are dropped first, and if the
// table is still full an arbitrary key is evicted. An attacker inventing keys cannot grow it without limit.
func (l *Limiter) makeRoom(now time.Time) {
	if len(l.buckets) < l.maxKeys {
		return
	}
	for k, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.rate >= l.burst {
			delete(l.buckets, k)
		}
	}
	for k := range l.buckets {
		if len(l.buckets) < l.maxKeys {
			return
		}
		delete(l.buckets, k)
	}
}

func (l *Limiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

// ClientIP returns the caller's address. Behind `trustedProxies` reverse proxies (each appends the address it saw to
// X-Forwarded-For) the real client is that many entries from the right; anything further left is client-supplied and
// ignored. With none configured only the connection's own address is used, so a header cannot be forged into a new identity.
func ClientIP(r *http.Request, trustedProxies int) string {
	remote := r.RemoteAddr
	if h, _, err := net.SplitHostPort(remote); err == nil {
		remote = h
	}
	if trustedProxies <= 0 {
		return remote
	}
	var parts []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
	}
	if len(parts) < trustedProxies {
		return remote // not as many proxy hops as promised: do not trust the header
	}
	ip := parts[len(parts)-trustedProxies]
	if net.ParseIP(ip) == nil {
		return remote
	}
	return ip
}
