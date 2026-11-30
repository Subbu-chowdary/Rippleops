package ratelimit

import (
	"fmt"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestBurstThenRefuseThenRefill(t *testing.T) {
	l := New(60, 3) // one a second, three at once
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("a", t0); !ok {
			t.Fatalf("request %d of the burst was refused", i+1)
		}
	}
	ok, wait := l.Allow("a", t0)
	if ok || wait < time.Second {
		t.Fatalf("fourth request: ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.Allow("a", t0.Add(1100*time.Millisecond)); !ok {
		t.Fatal("a token should have refilled after a second")
	}
	if ok, _ := l.Allow("a", t0.Add(1100*time.Millisecond)); ok {
		t.Fatal("only one token refilled")
	}
}

func TestRefillNeverExceedsTheBurst(t *testing.T) {
	l := New(60, 2)
	l.Allow("a", t0)
	later := t0.Add(time.Hour)
	for i := 0; i < 2; i++ {
		if ok, _ := l.Allow("a", later); !ok {
			t.Fatal("a long idle period refills to the burst")
		}
	}
	if ok, _ := l.Allow("a", later); ok {
		t.Fatal("but never beyond it")
	}
}

func TestKeysAreIndependent(t *testing.T) {
	l := New(1, 1)
	if ok, _ := l.Allow("a", t0); !ok {
		t.Fatal()
	}
	if ok, _ := l.Allow("a", t0); ok {
		t.Fatal("a is empty")
	}
	if ok, _ := l.Allow("b", t0); !ok {
		t.Fatal("b must not be affected by a")
	}
}

func TestMemoryIsBounded(t *testing.T) {
	l := New(60, 1)
	l.maxKeys = 50
	for i := 0; i < 5000; i++ {
		l.Allow(fmt.Sprintf("k%d", i), t0)
	}
	if n := l.size(); n > 50 {
		t.Fatalf("an attacker inventing keys grew the table to %d", n)
	}
}

func TestConcurrentUseNeverGrantsMoreThanTheBurst(t *testing.T) {
	l := New(0.0001, 10) // effectively no refill during the test
	var granted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.Allow("shared", t0); ok {
				granted.Add(1)
			}
		}()
	}
	wg.Wait()
	if granted.Load() != 10 {
		t.Fatalf("granted %d, want exactly the burst of 10", granted.Load())
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.5:4242"
	if got := ClientIP(r, 0); got != "10.0.0.5" {
		t.Fatalf("no proxy: %s", got)
	}
	// A client who sends its own X-Forwarded-For is only one entry; the proxy appends the address it really saw.
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.9")
	if got := ClientIP(r, 1); got != "203.0.113.9" {
		t.Fatalf("one proxy must read the rightmost entry, got %s", got)
	}
	if got := ClientIP(r, 0); got != "10.0.0.5" {
		t.Fatalf("with no trusted proxy the header is ignored, got %s", got)
	}
	if got := ClientIP(r, 2); got != "1.1.1.1" {
		t.Fatalf("two proxies read the second from the right, got %s", got)
	}
	if got := ClientIP(r, 5); got != "10.0.0.5" {
		t.Fatalf("fewer hops than promised: do not trust the header, got %s", got)
	}
	r.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := ClientIP(r, 1); got != "10.0.0.5" {
		t.Fatalf("garbage in the header is ignored, got %s", got)
	}
}
