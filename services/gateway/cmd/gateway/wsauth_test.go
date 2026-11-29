package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/safe"
)

func wsRequest(origin, host string, protos ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "http://"+host+"/api/live/ws", nil)
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Connection", "Upgrade")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	for _, p := range protos {
		r.Header.Add("Sec-WebSocket-Protocol", p)
	}
	return r
}

func TestWSAuthMovesCredentialsIntoHeadersAndStripsThem(t *testing.T) {
	var got *http.Request
	h := wsAuth([]string{"http://localhost:5173"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, wsRequest("http://localhost:5173", "gateway:8080", "rippleops.live.v1", "auth.JWT.PAYLOAD.SIG", "key.dev-key"))
	if got == nil {
		t.Fatalf("request was not passed on: %d", rec.Code)
	}
	if got.Header.Get("Authorization") != "Bearer JWT.PAYLOAD.SIG" || got.Header.Get("X-API-Key") != "dev-key" {
		t.Fatalf("credentials must become headers: %v", got.Header)
	}
	if p := got.Header.Get("Sec-WebSocket-Protocol"); p != "rippleops.live.v1" {
		t.Fatalf("tokens must not be forwarded upstream, got subprotocol %q", p)
	}
}

func TestWSAuthRejectsForeignOrigin(t *testing.T) {
	called := false
	h := wsAuth([]string{"http://localhost:5173"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, wsRequest("https://evil.example", "gateway:8080", "rippleops.live.v1", "auth.x"))
	if rec.Code != http.StatusForbidden || called {
		t.Fatalf("a foreign origin must be refused (code=%d called=%v)", rec.Code, called)
	}
}

func TestWSAuthAcceptsSameHostnameOnAnotherPort(t *testing.T) {
	called := false
	h := wsAuth([]string{"http://localhost:5173"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	// A phone on the LAN: page served by nginx on :5173, request Host without port.
	h.ServeHTTP(rec, wsRequest("http://192.168.1.20:5173", "192.168.1.20", "rippleops.live.v1"))
	if !called {
		t.Fatalf("same-host origin must be accepted (code=%d)", rec.Code)
	}
}

func TestWSAuthLeavesOtherRequestsAlone(t *testing.T) {
	var got *http.Request
	h := wsAuth(nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r }))
	r := httptest.NewRequest(http.MethodGet, "/api/schema", nil)
	r.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if got == nil {
		t.Fatal("non-WebSocket requests must pass through untouched")
	}
}

// The public API key ships in the web bundle, so key-only traffic must never open a Live session.
func TestLiveSocketRequiresASignedInUser(t *testing.T) {
	const secret, apiKey = "test-secret", "public-key"
	reached := 0
	chain := wsAuth(nil, safe.EdgeGate(apiKey, secret)(safe.MutationGate(secret, "svc-token")(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached++ }))))

	rec := httptest.NewRecorder()
	chain.ServeHTTP(rec, wsRequest("", "gateway:8080", "rippleops.live.v1", "key."+apiKey))
	if rec.Code != http.StatusUnauthorized || reached != 0 {
		t.Fatalf("an API key alone must be refused (code=%d reached=%d)", rec.Code, reached)
	}

	jwt, err := authz.IssueJWT(secret, authz.Claims{UserID: "u1", OrgID: "demo", Role: "operator"}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	chain.ServeHTTP(rec, wsRequest("", "gateway:8080", "rippleops.live.v1", "key."+apiKey, "auth."+jwt))
	if reached != 1 {
		t.Fatalf("a signed-in user must be let through (code=%d reached=%d)", rec.Code, reached)
	}
}
