// Package llm is a low-latency Gemini Flash client for voice-agent micro-calls.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Client talks to Gemini generateContent with short timeouts and a tiny LRU cache.
type Client struct {
	APIKey  string
	Base    string
	Model   string
	HTTP    *http.Client
	Timeout time.Duration

	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	at   time.Time
	body string
}

func NewFromEnv() *Client {
	key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	model := os.Getenv("GEMINI_VOICE_LLM_MODEL")
	if model == "" {
		// Flash for low TTFT on short prompts (intent / speak / slots). The "latest" alias follows Google's current
		// Flash model: pinned versions are retired (gemini-2.0-flash and gemini-2.5-flash now answer 404), and a
		// retired model made every model call fail and every answer fall back to the template.
		model = "gemini-flash-latest"
	}
	base := os.Getenv("GEMINI_API_BASE")
	if base == "" {
		base = "https://generativelanguage.googleapis.com/v1beta"
	}
	to := 2500 * time.Millisecond
	if ms := os.Getenv("RIPPLEOPS_VOICE_LLM_TIMEOUT_MS"); ms != "" {
		if n, err := time.ParseDuration(ms + "ms"); err == nil && n > 0 {
			to = n
		}
	}
	return &Client{
		APIKey:  key,
		Base:    strings.TrimRight(base, "/"),
		Model:   model,
		Timeout: to,
		HTTP:    &http.Client{Timeout: to + 500*time.Millisecond},
		cache:   map[string]cacheEntry{},
	}
}

// WithModel returns a client for the same service using another model. It has its own cache, since a cached answer
// from one model must not be served as another's. An empty or unchanged model returns the client itself.
func (c *Client) WithModel(model string) *Client {
	if c == nil || model == "" || model == c.Model {
		return c
	}
	return &Client{APIKey: c.APIKey, Base: c.Base, Model: model, HTTP: c.HTTP, Timeout: c.Timeout, cache: map[string]cacheEntry{}}
}

func (c *Client) Enabled() bool {
	return c != nil && c.APIKey != ""
}

func (c *Client) Generate(ctx context.Context, system, user string, maxTokens int) (string, error) {
	if !c.Enabled() {
		return "", fmt.Errorf("GEMINI_API_KEY not configured")
	}
	if maxTokens <= 0 {
		maxTokens = 128
	}
	cacheKey := c.Model + "|" + system + "|" + user + "|" + fmt.Sprint(maxTokens)
	if hit := c.cacheGet(cacheKey); hit != "" {
		return hit, nil
	}

	// The API key goes in a header, never the URL: a network error message includes the URL, and it was being logged.
	url := fmt.Sprintf("%s/models/%s:generateContent", c.Base, c.Model)
	payload := map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": system}},
		},
		"contents": []map[string]any{
			{"role": "user", "parts": []map[string]string{{"text": user}}},
		},
		"generationConfig": map[string]any{
			"temperature":     0.2,
			"maxOutputTokens": maxTokens,
			// Short, grounded answers need no reasoning pass; it cost about a second per answer (measured).
			"thinkingConfig": map[string]any{"thinkingBudget": 0},
		},
	}
	body, _ := json.Marshal(payload)
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.APIKey)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("gemini %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty gemini response")
	}
	text := strings.TrimSpace(parsed.Candidates[0].Content.Parts[0].Text)
	c.cachePut(cacheKey, text)
	return text, nil
}

func (c *Client) cacheGet(key string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.cache[key]
	if !ok {
		return ""
	}
	if time.Since(e.at) > 5*time.Minute {
		delete(c.cache, key)
		return ""
	}
	return e.body
}

func (c *Client) cachePut(key, body string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.cache) > 256 {
		c.cache = map[string]cacheEntry{}
	}
	c.cache[key] = cacheEntry{at: time.Now(), body: body}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
