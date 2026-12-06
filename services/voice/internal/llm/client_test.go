package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

// The API key must travel in a header, never in the URL: a network error message includes the URL, and one was
// logged with the key in it. The request also turns thinking off, which cost about a second per short answer.
func TestTheKeyNeverGoesInTheURL(t *testing.T) {
	var gotQuery, gotHeader string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery, gotHeader = r.URL.RawQuery, r.Header.Get("x-goog-api-key")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`))
	}))
	defer srv.Close()
	t.Setenv("GEMINI_API_KEY", "test-value-123")
	t.Setenv("GEMINI_API_BASE", srv.URL)
	c := NewFromEnv()
	if _, err := c.Generate(context.Background(), "s", "u", 10); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gotQuery, "test-value-123") || gotQuery != "" {
		t.Fatalf("the key reached the URL: %q", gotQuery)
	}
	if gotHeader != "test-value-123" {
		t.Fatalf("header = %q", gotHeader)
	}
	tc, _ := gotBody["generationConfig"].(map[string]any)["thinkingConfig"].(map[string]any)
	if tc == nil || tc["thinkingBudget"] != float64(0) {
		t.Fatalf("thinking must be off: %v", gotBody["generationConfig"])
	}
}

// The answer model must see the question: without it, it summarised the evidence instead of answering what was asked.
func TestSpeakSendsTheQuestion(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"In bin B-14, three left."}]}}]}`))
	}))
	defer srv.Close()
	t.Setenv("GEMINI_API_KEY", "x")
	t.Setenv("GEMINI_API_BASE", srv.URL)
	out, err := NewFromEnv().SpeakFromEvidenceLLM(context.Background(), "en-IN", "Where is SEAL-DV-22 stored?", map[string]any{"bin": "B-14"}, "fallback")
	if err != nil || out != "In bin B-14, three left." {
		t.Fatalf("%q %v", out, err)
	}
	if !strings.Contains(body, "Where is SEAL-DV-22 stored?") {
		t.Fatalf("the question was not sent: %s", body)
	}
}
