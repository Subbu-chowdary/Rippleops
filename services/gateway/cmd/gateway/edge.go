package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/ratelimit"
	"github.com/rippleops/rippleops/packages/go/safe"
)

// edgeGate picks the front door. In production (or RIPPLEOPS_REQUIRE_LOGIN=1) every route except sign-in, health
// and webhooks needs a signed-in user. Otherwise the older behaviour stays so local demos work with an API key.
func edgeGate(apiKey, jwtSecret, serviceToken string) func(http.Handler) http.Handler {
	if authz.RequireLoginEnabled() {
		return authz.RequireLogin(apiKey, jwtSecret, serviceToken)
	}
	return safe.EdgeGate(apiKey, jwtSecret)
}

// limitClass decides which budget a request spends.
func limitClass(r *http.Request) string {
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/auth/login") || strings.HasSuffix(p, "/auth/register"):
		return "login"
	case p == "/api/connectors/probe" || p == "/api/connectors/oauth/complete" || strings.HasSuffix(p, "/oauth/start"):
		return "probe" // makes this service fetch an address a person typed
	case p == "/api/turn" || p == liveWSPath || strings.HasPrefix(p, "/api/live") || strings.HasPrefix(p, "/v1/voice"):
		return "model"
	}
	return "global"
}

type limitConfig struct {
	perMinute float64
	burst     int
}

func limitFromEnv(name string, perMinute float64, burst int) limitConfig {
	c := limitConfig{perMinute, burst}
	if v, err := strconv.ParseFloat(os.Getenv("RIPPLEOPS_RATE_"+name+"_PER_MIN"), 64); err == nil && v >= 0 {
		c.perMinute = v
	}
	if v, err := strconv.Atoi(os.Getenv("RIPPLEOPS_RATE_" + name + "_BURST")); err == nil && v > 0 {
		c.burst = v
	}
	return c
}

// rateLimit throttles by client address. Sign-in attempts are the tightest budget (credential guessing), model
// calls next (they cost money), everything else is generous. RIPPLEOPS_RATE_<LOGIN|MODEL|GLOBAL>_PER_MIN and
// _BURST tune them; a per-minute of 0 turns that class off. trustedProxies is how many proxies in front of the
// gateway append to X-Forwarded-For (0 = ignore the header).
func rateLimit(trustedProxies int, next http.Handler) http.Handler {
	limits := map[string]*ratelimit.Limiter{}
	for class, cfg := range map[string]limitConfig{
		"login":  limitFromEnv("LOGIN", 10, 10),
		"model":  limitFromEnv("MODEL", 30, 15),
		"probe":  limitFromEnv("PROBE", 12, 6),
		"global": limitFromEnv("GLOBAL", 600, 120),
	} {
		if cfg.perMinute > 0 {
			limits[class] = ratelimit.New(cfg.perMinute, cfg.burst)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		ip := ratelimit.ClientIP(r, trustedProxies)
		class := limitClass(r)
		for _, c := range []string{class, "global"} {
			l := limits[c]
			if l == nil {
				continue
			}
			if ok, wait := l.Allow(c+"|"+ip, time.Now()); !ok {
				secs := int(wait.Seconds()) + 1
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				slog.Warn("rate limited", "class", c, "client", ip, "path", r.URL.Path)
				http.Error(w, fmt.Sprintf("too many requests, try again in %d seconds", secs), http.StatusTooManyRequests)
				return
			}
			if c == "global" {
				break
			}
		}
		next.ServeHTTP(w, r)
	})
}
