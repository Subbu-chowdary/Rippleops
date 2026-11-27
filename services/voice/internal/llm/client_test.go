package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGenerateAndCache(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{"content": map[string]any{"parts": []map[string]string{{"text": "search_knowledge"}}}},
			},
		})
	}))
	defer srv.Close()

	c := &Client{
		APIKey:  "test",
		Base:    srv.URL,
		Model:   "flash",
		Timeout: time.Second,
		HTTP:    srv.Client(),
		cache:   map[string]cacheEntry{},
	}
	out, err := c.Generate(context.Background(), "sys", "hello", 16)
	if err != nil {
		t.Fatal(err)
	}
	if out != "search_knowledge" {
		t.Fatalf("got %q", out)
	}
	_, err = c.Generate(context.Background(), "sys", "hello", 16)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("expected cache hit, calls=%d", calls)
	}
}

func TestClassifyIntentLLM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{"content": map[string]any{"parts": []map[string]string{{"text": "check_inventory"}}}},
			},
		})
	}))
	defer srv.Close()
	c := &Client{
		APIKey: "k", Base: srv.URL, Model: "m", Timeout: time.Second,
		HTTP: srv.Client(), cache: map[string]cacheEntry{},
	}
	got, err := c.ClassifyIntentLLM(context.Background(), "seal stock unda?", "te-IN")
	if err != nil || got != "check_inventory" {
		t.Fatalf("got %q err=%v", got, err)
	}
}

func TestExtractSlots(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{"content": map[string]any{"parts": []map[string]string{{"text": `{"machine_code":"LINE3-COMP","part_code":"SEAL-DV-22","assignee":"Ravi","due":"today","fault":"pressure drop","confirm":false}`}}}},
			},
		})
	}))
	defer srv.Close()
	c := &Client{
		APIKey: "k", Base: srv.URL, Model: "m", Timeout: time.Second,
		HTTP: srv.Client(), cache: map[string]cacheEntry{},
	}
	slots, err := c.ExtractSlots(context.Background(), "seal stock unda", "te-IN")
	if err != nil {
		t.Fatal(err)
	}
	if slots.PartCode != "SEAL-DV-22" {
		t.Fatalf("%#v", slots)
	}
}
