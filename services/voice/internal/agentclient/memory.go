package agentclient

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// MemoryClient fetches what a person has chosen to let the assistant remember, using their own token. It is best
// effort: any failure, an old auth service, or memory switched off all give an empty list, and a conversation never
// waits on it for more than a short timeout.
type MemoryClient struct {
	AuthURL string
	Client  *http.Client
	TTL     time.Duration

	mu    sync.Mutex
	cache map[string]memCached
}

type memCached struct {
	items []string
	at    time.Time
}

func NewMemoryClient(authURL string) *MemoryClient {
	return &MemoryClient{AuthURL: strings.TrimRight(authURL, "/"), Client: &http.Client{Timeout: 1500 * time.Millisecond}, TTL: 30 * time.Second, cache: map[string]memCached{}}
}

// Preferences returns the person's saved items, or nil.
func (m *MemoryClient) Preferences(ctx context.Context, token string) []string {
	if m == nil || m.AuthURL == "" || token == "" {
		return nil
	}
	h := sha256.Sum256([]byte(token))
	k := hex.EncodeToString(h[:8]) // never keep the token itself
	m.mu.Lock()
	if c, ok := m.cache[k]; ok && time.Since(c.at) < m.TTL {
		m.mu.Unlock()
		return c.items
	}
	m.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.AuthURL+"/v1/me/memory/context", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := m.Client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var out struct {
		Items []string `json:"items"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 64<<10)).Decode(&out); err != nil {
		return nil
	}
	m.mu.Lock()
	if len(m.cache) > 1000 {
		m.cache = map[string]memCached{}
	}
	m.cache[k] = memCached{items: out.Items, at: time.Now()}
	m.mu.Unlock()
	return out.Items
}
