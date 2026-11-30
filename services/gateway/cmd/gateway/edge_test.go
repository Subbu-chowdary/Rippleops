package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func ok() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
}

func hit(h http.Handler, method, path, ip string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.RemoteAddr = ip + ":1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestLoginIsThrottledPerClient(t *testing.T) {
	t.Setenv("RIPPLEOPS_RATE_LOGIN_PER_MIN", "1")
	t.Setenv("RIPPLEOPS_RATE_LOGIN_BURST", "3")
	h := rateLimit(0, ok())
	for i := 0; i < 3; i++ {
		if w := hit(h, "POST", "/api/auth/login", "10.0.0.1"); w.Code != http.StatusNoContent {
			t.Fatalf("attempt %d: %d", i, w.Code)
		}
	}
	w := hit(h, "POST", "/api/auth/login", "10.0.0.1")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("4th attempt: %d retry-after=%q", w.Code, w.Header().Get("Retry-After"))
	}
	if w := hit(h, "POST", "/api/auth/login", "10.0.0.2"); w.Code != http.StatusNoContent {
		t.Fatalf("another client must not be throttled: %d", w.Code)
	}
	if w := hit(h, "GET", "/healthz", "10.0.0.1"); w.Code != http.StatusNoContent {
		t.Fatalf("health must never be throttled: %d", w.Code)
	}
}

func TestSpoofedForwardedForDoesNotEscapeTheLimit(t *testing.T) {
	t.Setenv("RIPPLEOPS_RATE_LOGIN_PER_MIN", "1")
	t.Setenv("RIPPLEOPS_RATE_LOGIN_BURST", "2")
	h := rateLimit(0, ok()) // no trusted proxy: the header is ignored
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest("POST", "/api/auth/login", nil)
		r.RemoteAddr = "10.0.0.9:1"
		r.Header.Set("X-Forwarded-For", "1.2.3."+string(rune('0'+i)))
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	r := httptest.NewRequest("POST", "/api/auth/login", nil)
	r.RemoteAddr = "10.0.0.9:1"
	r.Header.Set("X-Forwarded-For", "9.9.9.9")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("rotating X-Forwarded-For escaped the limit: %d", w.Code)
	}
}

func TestModelRoutesHaveTheirOwnBudget(t *testing.T) {
	t.Setenv("RIPPLEOPS_RATE_MODEL_PER_MIN", "1")
	t.Setenv("RIPPLEOPS_RATE_MODEL_BURST", "1")
	h := rateLimit(0, ok())
	hit(h, "POST", "/api/turn", "10.0.0.3")
	if w := hit(h, "POST", "/api/turn", "10.0.0.3"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("model route: %d", w.Code)
	}
	if w := hit(h, "GET", "/api/schema", "10.0.0.3"); w.Code != http.StatusNoContent {
		t.Fatalf("other routes keep their own budget: %d", w.Code)
	}
}

func TestEdgeIsStrictInProduction(t *testing.T) {
	t.Setenv("RIPPLEOPS_ENV", "production")
	h := edgeGate("key", "fixture-jwt-signing-value-for-tests-only", "svc")(ok())
	if w := hit(h, "GET", "/api/schema", "10.0.0.4"); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous read in production: %d", w.Code)
	}
	if defaultOrg() != "" {
		t.Fatal("no default organisation in strict mode")
	}
}
