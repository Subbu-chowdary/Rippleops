package agentclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPreferencesUseTheCallersTokenAndAreCached(t *testing.T) {
	var calls atomic.Int32
	var gotAuth atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotAuth.Store(r.Header.Get("Authorization"))
		if r.URL.Path != "/v1/me/memory/context" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"items":["Short answers","Metric units"]}`))
	}))
	defer srv.Close()
	m := NewMemoryClient(srv.URL)
	got := m.Preferences(context.Background(), "tok-1")
	if len(got) != 2 || got[0] != "Short answers" || gotAuth.Load() != "Bearer tok-1" {
		t.Fatalf("%v %v", got, gotAuth.Load())
	}
	m.Preferences(context.Background(), "tok-1")
	if calls.Load() != 1 {
		t.Fatalf("second call should be cached, calls=%d", calls.Load())
	}
	m.Preferences(context.Background(), "tok-2")
	if calls.Load() != 2 {
		t.Fatal("a different person must not share a cache entry")
	}
	for k := range m.cache {
		if len(k) > 20 {
			t.Fatalf("cache key looks like a token: %q", k)
		}
	}
}

func TestPreferencesFailQuietly(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", 500) }))
	m := NewMemoryClient(down.URL)
	if m.Preferences(context.Background(), "t") != nil {
		t.Fatal("error status must give nothing")
	}
	down.Close()
	if NewMemoryClient(down.URL).Preferences(context.Background(), "t") != nil {
		t.Fatal("unreachable must give nothing")
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) }))
	defer slow.Close()
	sm := NewMemoryClient(slow.URL)
	sm.Client.Timeout = 50 * time.Millisecond
	start := time.Now()
	if sm.Preferences(context.Background(), "t") != nil || time.Since(start) > 250*time.Millisecond {
		t.Fatal("a slow auth service must not stall a conversation")
	}
	var none *MemoryClient
	if none.Preferences(context.Background(), "t") != nil || NewMemoryClient("").Preferences(context.Background(), "t") != nil || NewMemoryClient(down.URL).Preferences(context.Background(), "") != nil {
		t.Fatal("not configured or no token gives nothing")
	}
}
