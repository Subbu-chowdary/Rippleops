package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rippleops/rippleops/services/auth/internal/store"
)

type fakeMemory struct {
	mu      sync.Mutex
	enabled map[string]bool
	items   map[string][]store.Memory
	n       int
}

func newFakeMemory() *fakeMemory {
	return &fakeMemory{enabled: map[string]bool{}, items: map[string][]store.Memory{}}
}
func (f *fakeMemory) GetMemorySettings(_ context.Context, u string) (store.MemorySettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return store.MemorySettings{Enabled: f.enabled[u]}, nil
}
func (f *fakeMemory) SetMemoryEnabled(_ context.Context, u string, on bool) (store.MemorySettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled[u] = on
	return store.MemorySettings{Enabled: on}, nil
}
func (f *fakeMemory) ListMemories(_ context.Context, u string) ([]store.Memory, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]store.Memory{}, f.items[u]...), nil
}
func (f *fakeMemory) AddMemory(_ context.Context, u, kind, text string) (store.Memory, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.items[u] {
		if strings.EqualFold(m.Text, text) {
			return m, nil
		}
	}
	if len(f.items[u]) >= store.MaxMemories {
		return store.Memory{}, store.ErrMemoryFull
	}
	f.n++
	m := store.Memory{ID: "m" + string(rune('a'+f.n)), Kind: kind, Text: text, CreatedAt: time.Now()}
	f.items[u] = append(f.items[u], m)
	return m, nil
}
func (f *fakeMemory) DeleteMemory(_ context.Context, u, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, m := range f.items[u] {
		if m.ID == id {
			f.items[u] = append(f.items[u][:i], f.items[u][i+1:]...)
			return nil
		}
	}
	return store.ErrNotFound
}
func (f *fakeMemory) DeleteAllMemories(_ context.Context, u string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := int64(len(f.items[u]))
	delete(f.items, u)
	return n, nil
}

type memEnv struct {
	h  http.Handler
	st *fakeMemory
}

func newMemEnv() memEnv {
	st := newFakeMemory()
	mux := http.NewServeMux()
	registerMemoryRoutes(mux, st, testSecret)
	return memEnv{h: mux, st: st}
}

func (e memEnv) do(method, path, tok string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	r := httptest.NewRequest(method, path, &buf)
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func TestMemoryIsOffUntilThePersonTurnsItOn(t *testing.T) {
	e := newMemEnv()
	tok := token(t, "u1", "org-a", "operator")
	if c := e.do("POST", "/v1/me/memory", tok, map[string]string{"text": "I prefer short answers"}).Code; c != http.StatusConflict {
		t.Fatalf("storing before consent: %d", c)
	}
	e.do("PUT", "/v1/me/memory/settings", tok, map[string]bool{"enabled": true})
	if c := e.do("POST", "/v1/me/memory", tok, map[string]string{"text": "I prefer short answers"}).Code; c != http.StatusCreated {
		t.Fatalf("storing after consent: %d", c)
	}
	var ctx struct{ Items []string }
	_ = json.Unmarshal(e.do("GET", "/v1/me/memory/context", tok, nil).Body.Bytes(), &ctx)
	if len(ctx.Items) != 1 {
		t.Fatalf("assistant should see it: %v", ctx.Items)
	}
	// Turning it off stops use immediately but keeps the items the person can still see and delete.
	e.do("PUT", "/v1/me/memory/settings", tok, map[string]bool{"enabled": false})
	_ = json.Unmarshal(e.do("GET", "/v1/me/memory/context", tok, nil).Body.Bytes(), &ctx)
	if len(ctx.Items) != 0 {
		t.Fatalf("assistant must not use memory while it is off: %v", ctx.Items)
	}
	var mine struct {
		Items   []store.Memory
		Enabled bool
	}
	_ = json.Unmarshal(e.do("GET", "/v1/me/memory", tok, nil).Body.Bytes(), &mine)
	if mine.Enabled || len(mine.Items) != 1 {
		t.Fatalf("%+v", mine)
	}
}

func TestNobodyElseCanReadOrChangeMyMemory(t *testing.T) {
	e := newMemEnv()
	me := token(t, "u1", "org-a", "operator")
	e.do("PUT", "/v1/me/memory/settings", me, map[string]bool{"enabled": true})
	w := e.do("POST", "/v1/me/memory", me, map[string]string{"text": "Call me by my first name"})
	var m store.Memory
	_ = json.Unmarshal(w.Body.Bytes(), &m)

	admin := token(t, "boss", "org-a", "admin") // same organisation, even an admin
	other := token(t, "u2", "org-b", "operator")
	for _, tok := range []string{admin, other} {
		if body := e.do("GET", "/v1/me/memory", tok, nil).Body.String(); strings.Contains(body, "first name") {
			t.Fatalf("leaked to another user: %s", body)
		}
		if c := e.do("DELETE", "/v1/me/memory/"+m.ID, tok, nil).Code; c != http.StatusNotFound {
			t.Fatalf("deleting someone else's item: %d", c)
		}
	}
	if len(e.st.items["u1"]) != 1 {
		t.Fatal("the item must survive other users' delete attempts")
	}
	if c := e.do("GET", "/v1/me/memory", "", nil).Code; c != http.StatusUnauthorized {
		t.Fatalf("no token: %d", c)
	}
}

func TestMemoryRejectsPersonalDataSecretsAndBadInput(t *testing.T) {
	e := newMemEnv()
	tok := token(t, "u1", "org-a", "operator")
	e.do("PUT", "/v1/me/memory/settings", tok, map[string]bool{"enabled": true})
	for name, body := range map[string]map[string]string{
		"email":    {"text": "my email is ravi@plant.example"},
		"card":     {"text": "card 4111 1111 1111 1111"},
		"key":      {"text": "token AIza" + strings.Repeat("a", 35)},
		"empty":    {"text": "   "},
		"too long": {"text": strings.Repeat("x ", 200)},
		"bad kind": {"kind": "secret", "text": "ok"},
	} {
		if c := e.do("POST", "/v1/me/memory", tok, body).Code; c != http.StatusBadRequest {
			t.Errorf("%s: %d", name, c)
		}
	}
}

func TestMemoryDeleteOneAndDeleteAll(t *testing.T) {
	e := newMemEnv()
	tok := token(t, "u1", "org-a", "operator")
	e.do("PUT", "/v1/me/memory/settings", tok, map[string]bool{"enabled": true})
	var ids []string
	for _, s := range []string{"Short answers", "Use metric units", "Hindi when I mix languages"} {
		var m store.Memory
		_ = json.Unmarshal(e.do("POST", "/v1/me/memory", tok, map[string]string{"text": s}).Body.Bytes(), &m)
		ids = append(ids, m.ID)
	}
	if c := e.do("DELETE", "/v1/me/memory/"+ids[0], tok, nil).Code; c != http.StatusNoContent {
		t.Fatalf("delete one: %d", c)
	}
	var out struct{ Deleted int }
	_ = json.Unmarshal(e.do("DELETE", "/v1/me/memory", tok, nil).Body.Bytes(), &out)
	if out.Deleted != 2 || len(e.st.items["u1"]) != 0 {
		t.Fatalf("delete all: %+v left %d", out, len(e.st.items["u1"]))
	}
}

func TestMemoryIsBounded(t *testing.T) {
	e := newMemEnv()
	tok := token(t, "u1", "org-a", "operator")
	e.do("PUT", "/v1/me/memory/settings", tok, map[string]bool{"enabled": true})
	for i := 0; i < store.MaxMemories; i++ {
		if c := e.do("POST", "/v1/me/memory", tok, map[string]string{"text": "preference number " + strings.Repeat("x", i+1)}).Code; c != http.StatusCreated {
			t.Fatalf("item %d: %d", i, c)
		}
	}
	if c := e.do("POST", "/v1/me/memory", tok, map[string]string{"text": "one more"}).Code; c != http.StatusConflict {
		t.Fatalf("over the limit: %d", c)
	}
}
